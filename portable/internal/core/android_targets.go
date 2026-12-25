package core

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	webView83Profile = "webview-83"
	webView89Profile = "webview-89-bromite"
)

const webView83SystemSHA256 = "b9879a686e47e26d1ba1c2f2eafd417e5f9415d68a4e03a0c2adae47f3fb53ec"

const webView89SystemSHA256 = "f6a7424a15a09f514857cdbf7a48e496dda4d110df43f4ce1e4abcad10beb97c"

func isWebViewProfile(target string) bool {
	return target == webView83Profile || target == webView89Profile
}

var androidTargetPattern = regexp.MustCompile(`^android-[1-9][0-9]{0,2}(\.[0-9]{1,2})?$`)

func validAndroidTarget(target string) bool { return androidTargetPattern.MatchString(target) }

func (d *Devices) playImage(target string) string {
	return "system-images/" + target + "/" + playTag + "/" + d.abi + "/"
}

const aospTargetPrefix = "aosp-"

func isAOSPTarget(target string) bool {
	base, _, _ := strings.Cut(target, "@")
	if base != target {
		_, _, ok := derivedWebViewTarget(target)
		return ok
	}
	return strings.HasPrefix(base, aospTargetPrefix) && validAndroidTarget(strings.TrimPrefix(base, aospTargetPrefix))
}

func (p sdkPlatform) withImage(target, tag string) (sdkPlatform, error) {
	if !validAndroidTarget(target) || (tag != "default" && tag != playTag) {
		return p, fmt.Errorf("无效的 Android 系统镜像配置")
	}
	p.imageAPI = strings.TrimPrefix(target, "android-")
	p.imageBase = sdkImages
	if tag == "default" {
		p.imageBase = sdkAOSPImages
	}
	p.components = slices.Clone(p.components)
	for i, c := range p.components {
		if c.key != "image" {
			continue
		}
		c.dir = "system-images/" + target + "/" + tag + "/" + p.abi
		c.title = "Android API " + p.imageAPI + " 系统镜像"
		p.components[i] = c
	}
	return p, nil
}

func (d *Devices) targetImage(target string) (api, tag, display, image string) {
	if target == webView89Profile {
		return "android-30", "default", "AOSP", "system-images/android-30/androidpad-webview89/" + d.abi + "/"
	}
	if target == webView83Profile {
		return "android-30", "default", "AOSP", "system-images/android-30/default/" + d.abi + "/"
	}
	if api, profile, ok := derivedWebViewTarget(target); ok {
		return api, "default", "AOSP", "system-images/" + api + "/" + profile + "/" + d.abi + "/"
	}
	if isAOSPTarget(target) {
		api := strings.TrimPrefix(target, aospTargetPrefix)
		return api, "default", "AOSP", "system-images/" + api + "/default/" + d.abi + "/"
	}
	return target, playTag, "Google Play", d.playImage(target)
}

func (d *Devices) checkWebViewImage(target string) error {
	version, checksum := "83", webView83SystemSHA256
	if target == webView89Profile {
		version, checksum = "89（Bromite）", webView89SystemSHA256
	}
	if !d.mac || d.abi != "arm64-v8a" || !d.installedImage(target) {
		return fmt.Errorf("WebView %s 需要已验证的 Android 11 ARM64 AOSP 系统镜像。", version)
	}
	_, _, _, image := d.targetImage(target)
	f, err := os.Open(filepath.Join(d.sdk, filepath.FromSlash(image), "system.img"))
	if err != nil {
		return err
	}
	defer f.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil {
		return err
	}
	if fmt.Sprintf("%x", hash.Sum(nil)) != checksum {
		return fmt.Errorf("本机镜像与已验证的 WebView %s 镜像不同。", version)
	}
	return nil
}

func (d *Devices) installedPlayTarget(target string) bool {
	return validAndroidTarget(target) && d.installedImage(target)
}

func (d *Devices) installedImage(target string) bool {
	if !filepath.IsAbs(d.sdk) {
		return false
	}
	path := d.sdk
	_, _, _, image := d.targetImage(target)
	for _, part := range strings.Split(strings.TrimSuffix(image, "/"), "/") {
		path = filepath.Join(path, part)
		if !IsDirectory(path) {
			return false
		}
	}
	for _, name := range []string{"system.img", "vendor.img", "kernel-ranchu", "ramdisk.img"} {
		f, err := os.Lstat(filepath.Join(path, name))
		if err != nil || !f.Mode().IsRegular() || f.Size() == 0 {
			return false
		}
	}
	return true
}

func (d *Devices) checkTarget(target string) error {
	if isWebViewProfile(target) {
		return d.checkWebViewImage(target)
	}
	if target == androidTarget {
		return d.checkImage()
	}
	if !d.mac || !(d.installedPlayTarget(target) || (isAOSPTarget(target) && d.installedImage(target))) {
		return fmt.Errorf("未找到 %s 的 Google Play 系统镜像（%s）。", target, d.abi)
	}
	return nil
}
