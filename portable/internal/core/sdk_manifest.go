package core

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

const sdkRepo = "https://dl.google.com/android/repository/"
const sdkAOSPImages = sdkRepo + "sys-img/android/"
const sdkImages = sdkRepo + "sys-img/" + playTag + "/"
const sdkMaxXML = 16 << 20

type sdkIndex struct {
	XMLName  xml.Name
	Licenses []struct {
		ID   string `xml:"id,attr"`
		Text string `xml:",chardata"`
	} `xml:"license"`
	Items []struct {
		Path     string    `xml:"path,attr"`
		Obsolete *struct{} `xml:"obsolete"`
		Channels []sdkRef  `xml:"channelRef"`
		Terms    []sdkRef  `xml:"uses-license"`
		Revision []struct {
			Major   []string  `xml:"major"`
			Minor   []string  `xml:"minor"`
			Micro   []string  `xml:"micro"`
			Preview *struct{} `xml:"preview"`
		} `xml:"revision"`
		Archives []sdkArchive `xml:"archives>archive"`
	} `xml:"remotePackage"`
}
type sdkRef struct {
	Ref string `xml:"ref,attr"`
}
type sdkArchive struct {
	OS       []string `xml:"host-os"`
	Arch     []string `xml:"host-arch"`
	Complete []struct {
		Size     []string `xml:"size"`
		URL      []string `xml:"url"`
		Checksum []struct {
			Type  string `xml:"type,attr"`
			Value string `xml:",chardata"`
		} `xml:"checksum"`
	} `xml:"complete"`
}

func sdkReadIndex(data []byte, image bool) (*sdkIndex, error) {
	root := "sdk-repository"
	if image {
		root = "sdk-sys-img"
	}
	var index sdkIndex
	// encoding/xml never resolves external entities. Reject DTDs as well.
	if len(data) == 0 || len(data) > sdkMaxXML || bytes.Contains(data, []byte("<!DOCTYPE")) || bytes.Contains(data, []byte("<!ENTITY")) ||
		xml.Unmarshal(data, &index) != nil || index.XMLName.Local != root {
		return nil, errors.New("Google SDK 目录格式错误")
	}
	return &index, nil
}

func (p sdkPlatform) filename(key, file string) bool {
	var pattern string
	switch key {
	case "tools":
		pattern = `^platform-tools_r[0-9]+(\.[0-9]+)*-` + p.toolsOS + `\.zip$`
	case "emulator":
		pattern = `^emulator[-_]` + p.emulatorOS + "_" + p.arch + `-[0-9]+\.zip$`
	case "image":
		api := p.imageAPI
		if api == "" {
			api = androidAPI
		}
		pattern = "^" + p.abi + "-" + regexp.QuoteMeta(api) + `_r[0-9]+\.zip$`
	default:
		return false
	}
	return len(file) < 192 && regexp.MustCompile(pattern).MatchString(file)
}
func sdkBase(key string) string {
	if key == "image" {
		return sdkImages
	}
	return sdkRepo
}
func (p sdkPlatform) packageBase(key string) string {
	if key == "image" && p.imageBase != "" {
		return p.imageBase
	}
	return sdkBase(key)
}
func (pkg Package) valid(platform sdkPlatform) bool {
	base := platform.packageBase(pkg.Key)
	return pkg.Size > 0 && pkg.Size < 32<<30 && pkg.Version != "" && strings.TrimSpace(pkg.LicenseText) != "" &&
		regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`).MatchString(pkg.LicenseID) &&
		regexp.MustCompile(`^[a-f0-9]{40}$`).MatchString(pkg.sha1) &&
		strings.HasPrefix(pkg.url, base) && platform.filename(pkg.Key, strings.TrimPrefix(pkg.url, base))
}
func (index *sdkIndex) selectPackage(platform sdkPlatform, c sdkComponent) (Package, error) {
	invalid := fmt.Errorf("未找到唯一有效的稳定版组件「%s」", c.title)
	pkg := Package{Key: c.key, Title: c.title}
	for _, item := range index.Items {
		if item.Path != strings.ReplaceAll(c.dir, "/", ";") || len(item.Channels) != 1 || item.Channels[0].Ref != "channel-0" ||
			item.Obsolete != nil {
			continue
		}
		if pkg.Version != "" || len(item.Terms) != 1 || len(item.Revision) != 1 {
			return Package{}, invalid
		}
		r := item.Revision[0]
		if r.Preview != nil || len(r.Major) != 1 || len(r.Minor) > 1 || len(r.Micro) > 1 || len(r.Minor) == 0 && len(r.Micro) != 0 {
			return Package{}, invalid
		}
		var parts []string
		for _, field := range [][]string{r.Major, r.Minor, r.Micro} {
			if len(field) == 1 {
				value := strings.TrimSpace(field[0])
				if _, err := strconv.ParseUint(value, 10, 32); err != nil {
					return Package{}, invalid
				}
				parts = append(parts, value)
			}
		}
		pkg.Version = strings.Join(parts, ".")
		pkg.LicenseID = item.Terms[0].Ref
		for _, terms := range index.Licenses {
			if terms.ID == pkg.LicenseID {
				if pkg.LicenseText != "" || strings.TrimSpace(terms.Text) == "" {
					return Package{}, invalid
				}
				pkg.LicenseText = terms.Text
			}
		}
		for _, a := range item.Archives {
			if len(a.OS) > 1 || len(a.Arch) > 1 {
				return Package{}, invalid
			}
			if (len(a.OS) == 1 && strings.TrimSpace(a.OS[0]) != platform.os) || (len(a.OS) == 0 && c.key != "image") {
				continue
			}
			if (len(a.Arch) == 1 && strings.TrimSpace(a.Arch[0]) != platform.arch) || (len(a.Arch) == 0 && c.key == "emulator") {
				continue
			}
			if pkg.url != "" || len(a.Complete) != 1 {
				return Package{}, invalid
			}
			file := a.Complete[0]
			if len(file.URL) != 1 || len(file.Size) != 1 || len(file.Checksum) != 1 || !strings.EqualFold(file.Checksum[0].Type, "sha1") {
				return Package{}, invalid
			}
			size, err := strconv.ParseUint(strings.TrimSpace(file.Size[0]), 10, 63)
			if err != nil {
				return Package{}, invalid
			}
			pkg.url = platform.packageBase(pkg.Key) + strings.TrimSpace(file.URL[0])
			pkg.sha1 = strings.ToLower(strings.TrimSpace(file.Checksum[0].Value))
			pkg.Size = int64(size)
		}
	}
	if !pkg.valid(platform) {
		return Package{}, invalid
	}
	return pkg, nil
}
