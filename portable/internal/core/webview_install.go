package core

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type webViewRelease struct {
	version, provider, checksum, url string
	encoded                          bool
}

var webViewReleases = map[string]webViewRelease{
	"83": {
		version: "83.0.4103.120", provider: "com.android.webview",
		checksum: "4983241307f2ca52ae42f04f14725079da1060747a074abad52555a54b98fe6b",
		url:      "https://android.googlesource.com/platform/external/chromium-webview/+/dfec32b80087ffc5e8d01069672b6674b0ad3e3e/prebuilt/arm64/webview.apk?format=TEXT",
		encoded:  true,
	},
	"89": {
		version: "89.0.4389.117", provider: "com.android.webview",
		checksum: "f566d77b9f15b3c62859ba03d696a22258d02b50370b649287226a442fbb2f0c",
		url:      "https://github.com/bromite/bromite/releases/download/89.0.4389.117/arm64_SystemWebView.apk",
	},
	"99": {
		version: "99.0.4844.77", provider: "org.bromite.webview",
		checksum: "7a9fa43859e0a00f65feed2f5bf678d816a950b173db695350ec1735ac46e0c4",
		url:      "https://github.com/bromite/bromite/releases/download/99.0.4844.77/arm64_SystemWebView.apk",
	},
	"100": {
		version: "100.0.4896.135", provider: "org.bromite.webview",
		checksum: "88e509c91e3db1d77a419fe2c5a25bfafec0d87b36803d738d9862904ba92cd1",
		url:      "https://github.com/bromite/bromite/releases/download/100.0.4896.135/arm64_SystemWebView.apk",
	},
}

// This static AOSP resource overlay adds only the upstream Bromite signing
// certificate and preserves the stock provider. Its XML sources are adjacent.
//
//go:embed webview_overlay/overlay.base64
var webViewOverlayBase64 string

const maxWebViewAPK = 128 << 20

var derivedWebViewTag = regexp.MustCompile(`^androidpad-webview-(83|89|99|100)-[0-9]{1,20}$`)

func derivedWebViewTarget(target string) (string, string, bool) {
	base, tag, ok := strings.Cut(target, "@")
	if !ok || !strings.HasPrefix(base, aospTargetPrefix) || !validAndroidTarget(strings.TrimPrefix(base, aospTargetPrefix)) || !derivedWebViewTag.MatchString(tag) {
		return "", "", false
	}
	return strings.TrimPrefix(base, aospTargetPrefix), tag, true
}

func hashWebViewFile(ctx context.Context, path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > maxWebViewAPK {
		return "", errors.New("WebView 缓存不是有效的 APK 文件")
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, sdkReader{ctx, f})
	return fmt.Sprintf("%x", h.Sum(nil)), err
}

func (release webViewRelease) download(ctx context.Context, cache string) (string, error) {
	if err := sdkCheckPath(cache); err != nil {
		return "", err
	}
	if err := os.MkdirAll(cache, 0700); err != nil {
		return "", err
	}
	destination := filepath.Join(cache, "webview-"+release.checksum+".apk")
	if sum, err := hashWebViewFile(ctx, destination); err == nil && sum == release.checksum {
		return destination, nil
	}
	if !padAbsent(destination) {
		return "", errors.New("已有 WebView 缓存校验失败，已保留原文件")
	}
	client := http.Client{
		Timeout: 4 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			host := req.URL.Host
			if len(via) > 5 || req.URL.Scheme != "https" || req.URL.User != nil ||
				(host != "github.com" && host != "release-assets.githubusercontent.com" && host != "objects.githubusercontent.com" && host != "android.googlesource.com") {
				return errors.New("WebView 下载重定向异常")
			}
			return nil
		},
	}
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		last = release.fetch(ctx, &client, destination)
		if last == nil {
			return destination, nil
		}
	}
	return "", fmt.Errorf("下载 WebView %s：%w", release.version, last)
}

func (release webViewRelease) fetch(ctx context.Context, client *http.Client, destination string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, release.url, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	source := io.Reader(resp.Body)
	if release.encoded {
		source = base64.NewDecoder(base64.StdEncoding, source)
	}
	tmp, err := os.CreateTemp(filepath.Dir(destination), ".webview-download-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, hash), io.LimitReader(source, maxWebViewAPK+1))
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if n < 1 || n > maxWebViewAPK || fmt.Sprintf("%x", hash.Sum(nil)) != release.checksum {
		return errors.New("WebView APK 的 SHA-256 与发布版不符")
	}
	// A concurrent successful download may publish the same content first.
	if err = os.Link(tmp.Name(), destination); err != nil {
		if sum, e := hashWebViewFile(ctx, destination); e != nil || sum != release.checksum {
			return err
		}
	}
	return nil
}

func (d *Devices) prepareWebViewImage(ctx context.Context, api, major, cache string) (string, error) {
	release, ok := webViewReleases[major]
	if !ok || !d.mac || d.abi != "arm64-v8a" || !validAndroidTarget(api) {
		return "", errors.New("没有适合当前平台的 WebView 安装包")
	}
	baseTarget := aospTargetPrefix + api
	if err := d.checkTarget(baseTarget); err != nil {
		return "", err
	}
	apk, err := release.download(ctx, cache)
	if err != nil {
		return "", err
	}

	parent := filepath.Join(d.sdk, "system-images", api)
	if err = sdkCheckPath(parent); err != nil {
		return "", err
	}
	profile, err := os.MkdirTemp(parent, "androidpad-webview-"+major+"-")
	if err != nil {
		return "", err
	}
	keep := false
	defer func() {
		if !keep {
			_ = os.RemoveAll(profile)
		}
	}()
	dst := filepath.Join(profile, d.abi)
	if err = os.Mkdir(dst, 0755); err != nil {
		return "", err
	}
	_, _, _, relative := d.targetImage(baseTarget)
	src := filepath.Join(d.sdk, filepath.FromSlash(relative))
	copyImage := exec.CommandContext(ctx, "/bin/cp", "-cR", filepath.Clean(src)+"/.", dst)
	if out, e := copyImage.CombinedOutput(); e != nil {
		return "", fmt.Errorf("无法为新设备准备独立系统镜像：%w %s", e, out)
	}

	err = d.probeImage(ctx, baseTarget, true, func(p imageProbe) error {
		return release.stageProvider(p, apk)
	}, func(avd string) error {
		return d.materializeTestImage(ctx, avd, src, dst)
	})
	if err != nil {
		return "", err
	}
	target := baseTarget + "@" + filepath.Base(profile)
	if err = d.probeImage(ctx, target, false, func(p imageProbe) error {
		provider, version, _ := p.webView()
		if provider != release.provider || version != release.version {
			return fmt.Errorf("独立镜像启用了 %s %s，未能验证 %s %s", provider, version, release.provider, release.version)
		}
		return nil
	}); err != nil {
		return "", err
	}
	keep = true
	return target, nil
}

func (release webViewRelease) stageProvider(p imageProbe, apk string) error {
	kind := p.query("shell", "getprop", "ro.build.type")
	if (kind != "userdebug" && kind != "eng") || p.query("shell", "getprop", "ro.debuggable") != "1" ||
		strings.HasPrefix(p.query("shell", "pm", "path", "com.android.vending"), "package:") {
		return errors.New("只有隔离的 AOSP 调试镜像可以配置自定义系统 WebView")
	}
	step := func(args ...string) error {
		out, err := p.call(args...)
		if err != nil {
			return fmt.Errorf("%s：%s", args[0], out)
		}
		return nil
	}
	if err := step("root"); err != nil {
		return err
	}
	if err := step("wait-for-device"); err != nil {
		return err
	}
	if !p.matchesAVD() {
		return errors.New("测试设备身份已变化")
	}
	if err := step("remount"); err != nil {
		return err
	}

	var providerPath string
	if release.provider == "com.android.webview" {
		providerPath = strings.TrimPrefix(p.query("shell", "pm", "path", release.provider), "package:")
		if !regexp.MustCompile(`^/(system|product|system_ext)/app/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+\.apk$`).MatchString(providerPath) {
			return errors.New("当前 AOSP 镜像的系统 WebView 路径无法确认")
		}
	} else {
		providerPath = "/system/app/AndroidPadBromite/AndroidPadBromite.apk"
		overlay, err := base64.StdEncoding.DecodeString(webViewOverlayBase64)
		if err != nil {
			return err
		}
		file := filepath.Join(filepath.Dir(p.dir), "webview-overlay.apk")
		if err = os.WriteFile(file, overlay, 0600); err != nil {
			return err
		}
		const overlayPath = "/product/overlay/AndroidPadWebViewOverlay.apk"
		if err = step("shell", "mkdir", "-p", "/system/app/AndroidPadBromite", "/product/overlay"); err != nil {
			return err
		}
		if err = step("push", file, overlayPath); err != nil {
			return err
		}
		if err = step("shell", "chmod", "644", overlayPath); err != nil {
			return err
		}
		if err = step("shell", "restorecon", overlayPath); err != nil {
			return err
		}
	}
	if err := step("push", apk, providerPath); err != nil {
		return err
	}
	if err := step("shell", "chmod", "644", providerPath); err != nil {
		return err
	}
	if err := step("shell", "restorecon", "-R", filepath.Dir(providerPath)); err != nil {
		return err
	}
	if err := step("reboot"); err != nil {
		return err
	}
	if err := step("wait-for-disconnect"); err != nil {
		return err
	}
	for {
		if p.matchesAVD() && p.query("shell", "getprop", "sys.boot_completed") == "1" {
			provider, version, _ := p.webView()
			if provider == release.provider && version == release.version {
				return nil
			}
			if provider != "" && provider != release.provider {
				if _, err := p.call("shell", "cmd", "webviewupdate", "set-webview-implementation", release.provider); err == nil {
					provider, version, _ = p.webView()
					if provider == release.provider && version == release.version {
						return nil
					}
				}
			}
			if provider != "" {
				return fmt.Errorf("所选 Android 镜像实际启用了 %s %s，无法配置 WebView %s", provider, version, release.version)
			}
		}
		select {
		case <-p.ctx.Done():
			return errors.New("配置 WebView 后，隔离测试机未能重新启动")
		case <-time.After(2 * time.Second):
		}
	}
}

func (p imageProbe) matchesAVD() bool {
	path := strings.TrimSpace(strings.Split(p.query("emu", "avd", "path"), "\n")[0])
	if !filepath.IsAbs(path) {
		return false
	}
	got, e := filepath.EvalSymlinks(path)
	want, e2 := filepath.EvalSymlinks(p.dir)
	return e == nil && e2 == nil && got == want
}

func (d *Devices) materializeTestImage(ctx context.Context, avd, src, dst string) error {
	qemu := d.binary("emulator", "qemu-img")
	disk := filepath.Join(avd, "system.img.qcow2")
	out, err := exec.CommandContext(ctx, qemu, "info", "--output=json", disk).Output()
	if err != nil {
		return fmt.Errorf("无法读取测试机的系统盘：%w", err)
	}
	var info struct {
		Backing string `json:"full-backing-filename"`
		Size    int64  `json:"virtual-size"`
	}
	if json.Unmarshal(out, &info) != nil || info.Size <= 0 || info.Size > 32<<30 {
		return errors.New("测试机系统盘的格式或大小异常")
	}
	backing, e := filepath.EvalSymlinks(info.Backing)
	base, e2 := filepath.EvalSymlinks(filepath.Join(src, "system.img"))
	if e != nil || e2 != nil || backing != base {
		return errors.New("测试机系统盘与所选官方基础镜像不匹配")
	}
	staged := filepath.Join(dst, ".system.new")
	if out, err = exec.CommandContext(ctx, qemu, "convert", "-f", "qcow2", "-O", "raw", disk, staged).CombinedOutput(); err != nil {
		return fmt.Errorf("无法导出独立系统镜像：%w %s", err, out)
	}
	return os.Rename(staged, filepath.Join(dst, "system.img"))
}
