package core

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha1"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSDKOfficialIndexes(t *testing.T) {
	repo, images := os.Getenv("ANDROIDPAD_REPO_XML"), os.Getenv("ANDROIDPAD_IMAGES_XML")
	if repo == "" && images == "" {
		t.Skip("set ANDROIDPAD_REPO_XML and ANDROIDPAD_IMAGES_XML to local copies of the official catalogs")
	}
	load := func(name string, images bool) *sdkIndex {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		i, err := sdkReadIndex(b, images)
		if err != nil {
			t.Fatal(err)
		}
		return i
	}
	tools, system := load(repo, false), load(images, true)
	for _, tc := range [][2]string{{"windows", "amd64"}, {"linux", "amd64"}, {"darwin", "amd64"}, {"darwin", "arm64"}} {
		target, err := sdkTarget(tc[0], tc[1])
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range target.components {
			index := tools
			if c.key == "image" {
				index = system
			}
			pkg, err := index.selectPackage(target, c)
			if err != nil {
				t.Fatal(tc, c.key, err)
			}
			if pkg.Size <= 0 || len(pkg.LicenseText) < 1000 {
				t.Fatal("invalid metadata")
			}
			t.Log(tc, path.Base(pkg.url), pkg.Size, pkg.Version, pkg.LicenseID, len(pkg.LicenseText))
		}
	}
}

func sdkTestXML(archive string) []byte {
	return []byte(`<sdk:sdk-repository xmlns:sdk="urn:test">
    <license id="test-id">Example &amp; test

  End.</license>
    <remotePackage path="platform-tools"><channelRef ref="channel-2"/></remotePackage>
    <remotePackage path="platform-tools"><uses-license ref="test-id"/><revision><major>42</major><minor>0</minor><micro>1</micro></revision>
    <channelRef ref="channel-0"/><archives>
    <archive><host-os>linux</host-os><complete><size>50</size><checksum type="sha1">` + strings.Repeat("a", 40) + `</checksum><url>` + archive + `</url></complete>
    <patches><patch><url>unused.zip</url></patch></patches></archive></archives></remotePackage></sdk:sdk-repository>`)
}

func TestSDKIndex(t *testing.T) {
	p, _ := sdkTarget("linux", "amd64")
	sample := sdkTestXML("platform-tools_r42.0.1-linux.zip")
	repo, err := sdkReadIndex(sample, false)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := repo.selectPackage(p, p.components[0])
	if err != nil || pkg.LicenseText != "Example & test\n\n  End." || pkg.Version != "42.0.1" || pkg.Size != 50 {
		t.Fatal(pkg, err)
	}
	for _, name := range []string{"../archive.zip", "https://other.example.org/sdk.zip", "platform-tools_r42.0.1-win.zip", "%2f.zip"} {
		r, err := sdkReadIndex(sdkTestXML(name), false)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = r.selectPackage(p, p.components[0]); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
	for _, tc := range [][2]string{{"channel-0", "channel-2"}, {"sha1", "md5"}, {"test-id\">", "another-id\">"}, {"<size>50", "<size>-1"}, {"linux</host-os>", "windows</host-os>"}} {
		r, err := sdkReadIndex(bytes.ReplaceAll(sample, []byte(tc[0]), []byte(tc[1])), false)
		if err == nil {
			_, err = r.selectPackage(p, p.components[0])
		}
		if err == nil {
			t.Fatalf("accepted bad field %q", tc[0])
		}
	}
	if _, err := sdkReadIndex(append([]byte("<!DOCTYPE note>"), sample...), false); err == nil {
		t.Fatal("accepted DTD")
	}
	if _, err := sdkTarget("windows", "arm64"); err == nil {
		t.Fatal("unexpected ARM Windows support")
	}
	for _, address := range []string{"http://dl.google.com/a", "https://dl.google.com.evil.test/a", "https://dl.google.com:444/a", "https://abc@dl.google.com/a", "https://badgoogle.com/a"} {
		u, _ := url.Parse(address)
		if sdkAllowedURL(u) {
			t.Fatal("unsafe URL", u)
		}
	}
}

type sdkTestTransport func(*http.Request) (*http.Response, error)

func (f sdkTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func sdkStub(t *testing.T, handler sdkTestTransport) {
	t.Helper()
	old := sdkHTTP
	client := *old
	client.Transport = handler
	sdkHTTP = &client
	t.Cleanup(func() { sdkHTTP = old })
}
func sdkResponse(code int, b []byte) *http.Response {
	return &http.Response{StatusCode: code, ContentLength: int64(len(b)), Body: io.NopCloser(bytes.NewReader(b)), Header: http.Header{}}
}

func sdkTestPackage(data []byte, filename string) Package {
	return Package{Key: "tools", Title: "ADB", Size: int64(len(data)), Version: "42.0.1", LicenseID: "test-id", LicenseText: "Illustrative terms", url: sdkRepo + filename, sha1: fmt.Sprintf("%x", sha1.Sum(data))}
}

func TestSDKDownload(t *testing.T) {
	data := []byte("a full sample archive")
	pkg := sdkTestPackage(data, "platform-tools_r42.0.1-linux.zip")
	cache := t.TempDir()
	noop := func(string, int64, int64) {}
	partial := filepath.Join(cache, "androidpad-"+pkg.sha1+".part")
	if err := os.WriteFile(partial, data[:4], 0600); err != nil {
		t.Fatal(err)
	}
	for _, code := range []int{206, 200} {
		if err := os.WriteFile(partial, data[:4], 0600); err != nil {
			t.Fatal(err)
		}
		called := false
		sdkStub(t, func(req *http.Request) (*http.Response, error) {
			called = true
			if req.Header.Get("Range") != "bytes=4-" {
				t.Fatal("expected Range")
			}
			if code == 200 {
				return sdkResponse(code, data), nil
			}
			resp := sdkResponse(code, data[4:])
			resp.Header.Set("Content-Range", fmt.Sprintf("bytes 4-%d/%d", len(data)-1, len(data)))
			return resp, nil
		})
		archive, err := sdkDownload(context.Background(), cache, pkg, noop)
		if err != nil || !called {
			t.Fatal(err)
		}
		bad := pkg
		bad.sha1 = strings.Repeat("b", 40)
		if sdkVerify(context.Background(), archive, bad) == nil {
			t.Fatal("unverified file")
		}
		b, err := os.ReadFile(archive)
		if removeErr := os.Remove(archive); removeErr != nil {
			t.Fatal(removeErr)
		}
		if err != nil || !bytes.Equal(b, data) {
			t.Fatal("bad resume")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := sdkDownload(ctx, cache, pkg, noop); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

type sdkTestEntry struct {
	name, text string
	mode       os.FileMode
}

func sdkTestZIP(t *testing.T, members ...sdkTestEntry) []byte {
	t.Helper()
	var data bytes.Buffer
	w := zip.NewWriter(&data)
	for _, e := range members {
		header := &zip.FileHeader{Name: e.name}
		header.SetMode(e.mode)
		f, err := w.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = io.WriteString(f, e.text); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestSDKExtraction(t *testing.T) {
	root := t.TempDir()
	archive := filepath.Join(root, "sample.zip")
	c := sdkComponent{"tools", "Test", "platform-tools", []string{"adb"}}
	run := func(extra ...sdkTestEntry) error {
		data := sdkTestZIP(t, append([]sdkTestEntry{{"platform-tools/adb", "adb", 0755}, {"platform-tools/source.properties", "Pkg.Revision=1", 0644}}, extra...)...)
		if err := os.WriteFile(archive, data, 0600); err != nil {
			t.Fatal(err)
		}
		return sdkUnpack(context.Background(), archive, filepath.Join(root, "sdk"), c)
	}
	for _, entry := range []sdkTestEntry{
		{"platform-tools/../../escape", "oops", 0644},
		{"platform-tools/a\\b", "oops", 0644},
		{"platform-tools/jump", "../../escape", os.ModeSymlink | 0777},
		{"platform-tools/jump", "/tmp/escape", os.ModeSymlink | 0777},
		{"platform-tools/jump", "target/../../escape", os.ModeSymlink | 0777},
		{"platform-tools/jump", "../platform-tools/adb", os.ModeSymlink | 0777},
		{"platform-tools/adb", "duplicate", 0755},
	} {
		if err := run(entry); err == nil {
			t.Fatalf("accepted %#v", entry)
		}
	}
	if runtime.GOOS != "windows" {
		if err := run(sdkTestEntry{"platform-tools/lib/link", "../adb", os.ModeSymlink | 0777}); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(root, "sdk/platform-tools/lib/link"))
		if err != nil || string(b) != "adb" {
			t.Fatal("broken relative link", err)
		}
		if err = run(); err == nil {
			t.Fatal("overwrote existing SDK component")
		}
	}
}

func TestSDKOfflineInstall(t *testing.T) {
	p, err := sdkTarget(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		t.Skip(err)
	}
	root := t.TempDir()
	sdk, cache := filepath.Join(root, "sdk"), filepath.Join(root, "cache")
	if ok, err := SDKReady(sdk); ok || err != nil {
		t.Fatal(ok, err)
	}
	if _, err = os.Lstat(sdk); !os.IsNotExist(err) {
		t.Fatal("detection changed disk")
	}
	for _, c := range p.components[1:] {
		for _, f := range c.files {
			dst := filepath.Join(sdk, c.dir, f)
			if err = os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(dst, []byte("keep"), 0755); err != nil {
				t.Fatal(err)
			}
		}
	}
	data := sdkTestZIP(t, sdkTestEntry{"platform-tools/" + p.components[0].files[0], "bin", 0755}, sdkTestEntry{"platform-tools/source.properties", "Pkg.Revision=1", 0644})
	pkg := sdkTestPackage(data, "platform-tools_r42.0.1-"+p.toolsOS+".zip")
	calls := 0
	sdkStub(t, func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.String() != pkg.url {
			t.Fatal("unexpected request", req.URL)
		}
		return sdkResponse(200, data), nil
	})
	for i := 0; i < 2; i++ {
		if err = InstallSDK(context.Background(), sdk, cache, []Package{pkg}, nil); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 {
		t.Fatal("reinstalled component")
	}
	if ok, err := SDKReady(sdk); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if plans, err := PlanSDK(context.Background(), sdk); len(plans) != 0 || err != nil {
		t.Fatal(plans, err)
	}
	if err = os.Remove(filepath.Join(sdk, "platform-tools", p.components[0].files[0])); err != nil {
		t.Fatal(err)
	}
	if _, err = SDKReady(sdk); err == nil {
		t.Fatal("incomplete SDK accepted")
	}
}

func TestSDKCancelAndResume(t *testing.T) {
	data := bytes.Repeat([]byte("test"), 100000)
	pkg := sdkTestPackage(data, "platform-tools_r42.0.1-linux.zip")
	cache := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// Cancel the transfer after the first write. The next call must resume it.
	sdkStub(t, func(req *http.Request) (*http.Response, error) {
		return sdkResponse(200, data), nil
	})
	var last int64
	_, err := sdkDownload(ctx, cache, pkg, func(_ string, done, total int64) {
		if done > 0 && done < total {
			last = done
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) || last == 0 {
		t.Fatal("no incomplete transfer", last, err)
	}
	sdkStub(t, func(req *http.Request) (*http.Response, error) {
		if req.Header.Get("Range") != fmt.Sprintf("bytes=%d-", last) {
			t.Fatal("lost checkpoint")
		}
		response := sdkResponse(206, data[last:])
		response.Header.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", last, len(data)-1, len(data)))
		return response, nil
	})
	archive, err := sdkDownload(context.Background(), cache, pkg, func(string, int64, int64) {})
	if err != nil {
		t.Fatal(err)
	}
	if err = sdkVerify(context.Background(), archive, pkg); err != nil {
		t.Fatal(err)
	}
}

func TestSDKRejectWrongRange(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "part-")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err = file.WriteString("abc"); err != nil {
		t.Fatal(err)
	}
	pkg := sdkTestPackage([]byte("abcdef"), "platform-tools_r42.0.1-linux.zip")
	sdkStub(t, func(req *http.Request) (*http.Response, error) {
		response := sdkResponse(206, []byte("xxx"))
		response.Header.Set("Content-Range", "bytes 0-2/6")
		return response, nil
	})
	if err = sdkTransfer(context.Background(), file, pkg, 3, func(string, int64, int64) {}); err == nil {
		t.Fatal("accepted wrong range")
	}
	if info, err := file.Stat(); err != nil || info.Size() != 3 {
		t.Fatal("changed file on bad range")
	}
}

func TestSDKRetryChecksumMismatch(t *testing.T) {
	good := []byte("test")
	pkg := sdkTestPackage(good, "platform-tools_r42.0.1-linux.zip")
	calls := 0
	sdkStub(t, func(req *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return sdkResponse(200, []byte("oops")), nil
		}
		return sdkResponse(200, good), nil
	})
	if _, err := sdkDownload(context.Background(), t.TempDir(), pkg, func(string, int64, int64) {}); err != nil || calls != 2 {
		t.Fatal(calls, err)
	}
}

func TestSDKMissingOnly(t *testing.T) {
	p, err := sdkTarget(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	for _, c := range p.components[1:] {
		for _, file := range c.files {
			name := filepath.Join(dir, c.dir, filepath.FromSlash(file))
			if err = os.MkdirAll(filepath.Dir(name), 0755); err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(name, []byte("keep"), 0755); err != nil {
				t.Fatal(err)
			}
		}
	}
	sdkStub(t, func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != sdkRepo+"repository2-3.xml" {
			t.Fatal(req.URL)
		}
		xml := sdkTestXML("platform-tools_r42.0.1-" + p.toolsOS + ".zip")
		xml = bytes.ReplaceAll(xml, []byte(">linux<"), []byte(">"+p.os+"<"))
		return sdkResponse(200, xml), nil
	})
	plans, err := PlanSDK(context.Background(), dir)
	if err != nil || len(plans) != 1 || plans[0].Key != "tools" {
		t.Fatal(err, plans)
	}
}

func TestSDKDarwinManifest(t *testing.T) {
	target, err := sdkTarget("darwin", "arm64")
	if err != nil {
		t.Fatal(err)
	}
	sha := strings.Repeat("BA", 20)
	data := `<sdk-repository><license id="mac">Terms &amp; details</license>
        <remotePackage path="emulator"><channelRef ref="channel-0"/><revision><major>37</major></revision>
        <uses-license ref="mac"/><archives>
            <archive><host-os>macosx</host-os><host-arch>x64</host-arch><complete><url>intel.zip</url></complete></archive>
            <archive><host-os>macosx</host-os><host-arch>aarch64</host-arch>
            <complete><size>37</size><url>emulator-darwin_aarch64-123.zip</url><checksum type="sha1">` + sha + `</checksum></complete>
            <patches><patch><url>ignored.zip</url></patch></patches></archive>
        </archives></remotePackage></sdk-repository>`
	parse := func(xml string) (Package, error) {
		idx, err := sdkReadIndex([]byte(xml), false)
		if err != nil {
			return Package{}, err
		}
		return idx.selectPackage(target, target.components[1])
	}
	pkg, err := parse(data)
	if err != nil || pkg.Version != "37" || pkg.url != sdkRepo+"emulator-darwin_aarch64-123.zip" || pkg.sha1 != strings.ToLower(sha) || pkg.LicenseText != "Terms & details" {
		t.Fatal(pkg, err)
	}
	for _, edit := range [][2]string{
		{"<host-arch>aarch64</host-arch>", ""},
		{"darwin_aarch64-", "darwin_x64-"},
		{"<license", `<license id="mac"></license><license`},
		{"<major>", "<major>42</major><major>"},
		{"<size>", "<size>20</size><size>"},
		{"<url>emulator", "<url>wrong.zip</url><url>emulator"},
		{"<checksum", `<checksum type="sha1">invalid</checksum><checksum`},
	} {
		if _, err := parse(strings.Replace(data, edit[0], edit[1], 1)); err == nil {
			t.Errorf("accepted ambiguous or incompatible metadata %q", edit)
		}
	}
}

func TestSDKInstallLockAndLegacyResume(t *testing.T) {
	p, err := sdkTarget(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		t.Skip(err)
	}
	root := t.TempDir()
	sdk, cache := filepath.Join(root, "sdk"), filepath.Join(root, "cache")
	lock, err := sdkInstallLock(cache)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	var plan []Package
	var total int64
	for _, c := range p.components {
		dir := path.Base(c.dir)
		entries := []sdkTestEntry{{dir + "/source.properties", "Pkg.Revision=1", 0644}}
		for _, name := range c.files {
			entries = append(entries, sdkTestEntry{dir + "/" + name, "fixture", 0755})
		}
		data := sdkTestZIP(t, entries...)
		name := map[string]string{
			"tools":    "platform-tools_r42.0.1-" + p.toolsOS + ".zip",
			"emulator": "emulator-" + p.emulatorOS + "_" + p.arch + "-123.zip",
			"image":    p.abi + "-36.1_r01.zip",
		}[c.key]
		pkg := sdkTestPackage(data, name)
		pkg.Key, pkg.Title, pkg.url = c.key, c.title, sdkBase(c.key)+name
		plan = append(plan, pkg)
		total += pkg.Size
		entry := "androidpad-" + pkg.sha1 + ".part"
		if runtime.GOOS == "darwin" {
			entry = pkg.Key + "-" + pkg.sha1 + ".zip"
		}
		if err := os.WriteFile(filepath.Join(cache, entry), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	sdkStub(t, func(req *http.Request) (*http.Response, error) {
		t.Fatalf("unexpected request despite local archive %s", req.URL)
		return nil, nil
	})
	if err := InstallSDK(context.Background(), sdk, cache, plan, nil); err == nil {
		t.Fatal("concurrent install accepted")
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(sdk); !os.IsNotExist(err) {
		t.Fatal("concurrent installer modified SDK")
	}
	var last int64
	if err := InstallSDK(context.Background(), sdk, cache, plan, func(label string, done, size int64) {
		if size != total || done < last || done > total {
			t.Fatalf("invalid cumulative progress %s %d/%d", label, done, size)
		}
		last = done
	}); err != nil {
		t.Fatal(err)
	}
	if ready, err := SDKReady(sdk); err != nil || !ready || last != total {
		t.Fatal(ready, err, last, total)
	}
	if pkgs, err := PlanSDK(context.Background(), sdk); err != nil || len(pkgs) != 0 {
		t.Fatal(pkgs, err)
	}
}

func TestSDKResumeInterruptedFullResponse(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "partial")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err = f.WriteString("abc"); err != nil {
		t.Fatal(err)
	}
	pkg := sdkTestPackage([]byte("abcdef"), "platform-tools_r42.0.1-darwin.zip")
	sdkStub(t, func(req *http.Request) (*http.Response, error) {
		resp := sdkResponse(http.StatusOK, nil)
		resp.ContentLength = pkg.Size
		return resp, nil
	})
	err = sdkTransfer(context.Background(), f, pkg, 3, func(string, int64, int64) {})
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(f.Name()); err != nil || string(data) != "abc" {
		t.Fatal("interrupted 200 lost checkpoint", err)
	}
}

func TestSDKRefuseIntermediateLink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating NTFS symlinks requires privileges")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(home, "Library")); err != nil {
		t.Fatal(err)
	}
	if _, err := sdkInstallLock(filepath.Join(home, "Library", "Caches", "Downloads")); err == nil {
		t.Fatal("followed symlink to cache")
	}
	if _, err := os.Lstat(filepath.Join(outside, "Caches")); !os.IsNotExist(err) {
		t.Fatal("cache created through symlink")
	}
	if _, err := SDKReady(filepath.Join(home, "Library", "Android", "sdk")); err == nil {
		t.Fatal("followed symlink to SDK")
	}
}

func TestSDKDarwinInstallGuards(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS SDK storage")
	}
	root := t.TempDir()
	if err := sdkSpace(root, 1<<62); err == nil {
		t.Fatal("accepted impossible free space requirement")
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "Library")); err != nil {
		t.Fatal(err)
	}
	if _, err := SDKReady(filepath.Join(root, "Library", "Android", "sdk")); err == nil {
		t.Fatal("followed linked Library under the native home")
	}
	cache := t.TempDir()
	original := filepath.Join(cache, "original")
	if err := os.WriteFile(original, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(original, filepath.Join(cache, "install.lock")); err != nil {
		t.Fatal(err)
	}
	if lock, err := sdkInstallLock(cache); err == nil {
		lock.Close()
		t.Fatal("accepted hard-linked installation lock")
	}
}
