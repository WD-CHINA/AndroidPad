package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	androidAPI    = "36.1"
	androidTarget = "android-" + androidAPI
	playTag       = "google_apis_playstore"
	imageRoot     = "system-images/" + androidTarget + "/" + playTag + "/"
)

// Package is an entry in the core's installation plan. Both front ends can
// display the terms, but neither supplies the URL, checksum or destination.
type Package struct {
	Key         string `json:"key"`
	Title       string `json:"title"`
	Version     string `json:"version"`
	Size        int64  `json:"size"`
	LicenseID   string `json:"licenseID"`
	LicenseText string `json:"licenseText"`
	url, sha1   string
}

type sdkPlatform struct {
	os, arch, abi, toolsOS, emulatorOS string
	components                         []sdkComponent
	imageAPI, imageBase                string
}

type sdkComponent struct {
	key, title, dir string
	files           []string
}

func sdkTarget(goos, goarch string) (sdkPlatform, error) {
	p := sdkPlatform{os: goos, arch: "x64", abi: "x86_64", toolsOS: goos, emulatorOS: goos}
	ext, cpu, qemu := "", "x86_64", "x86_64"
	switch goos {
	case "windows":
		ext, p.toolsOS = ".exe", "win"
	case "linux":
	case "darwin":
		p.os = "macosx"
		if goarch == "arm64" {
			p.arch, p.abi, cpu, qemu = "aarch64", "arm64-v8a", "aarch64", "aarch64"
		}
	default:
		return p, fmt.Errorf("暂不支持 %s 平台", goos)
	}
	if goarch != "amd64" && !(goos == "darwin" && goarch == "arm64") {
		return p, fmt.Errorf("暂不支持 %s/%s", goos, goarch)
	}
	p.components = []sdkComponent{
		{"tools", "Android SDK Platform-Tools", "platform-tools", []string{"adb" + ext}},
		{"emulator", "Android Emulator", "emulator", []string{"emulator" + ext, "qemu/" + goos + "-" + cpu + "/qemu-system-" + qemu + ext}},
		{"image", "Google Play 系统镜像 · API " + androidAPI, imageRoot + p.abi, []string{"system.img", "vendor.img", "kernel-ranchu", "ramdisk.img"}},
	}
	return p, nil
}

func (c sdkComponent) check(root string) error {
	for _, name := range c.files {
		file := filepath.Join(root, filepath.FromSlash(name))
		info, err := os.Lstat(file)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 ||
			(runtime.GOOS != "windows" && c.key != "image" && info.Mode().Perm()&0111 == 0) {
			return fmt.Errorf("缺少有效的 %s", file)
		}
	}
	return nil
}

func (c sdkComponent) missing(sdk string) (bool, error) {
	dir := filepath.Join(sdk, filepath.FromSlash(c.dir))
	if err := sdkCheckPath(dir); err != nil {
		return false, err
	}
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if !info.IsDir() {
		return false, fmt.Errorf("已有路径 %s 不是普通目录，已保留原文件", dir)
	}
	if err = c.check(dir); err != nil {
		return false, fmt.Errorf("已安装的 %s 不完整，请修复或移走原目录后再试。%w", c.title, err)
	}
	return false, nil
}

func sdkMissing(sdk string) (sdkPlatform, []sdkComponent, error) {
	return sdkMissingTarget(sdk, "", "")
}

func sdkMissingTarget(sdk, target, tag string) (sdkPlatform, []sdkComponent, error) {
	platform, err := sdkTarget(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return platform, nil, err
	}
	if !filepath.IsAbs(sdk) {
		return platform, nil, errors.New("SDK 目录必须为绝对路径")
	}
	if err := sdkCheckPath(sdk); err != nil {
		return platform, nil, err
	}
	if target != "" {
		var e error
		platform, e = platform.withImage(target, tag)
		if e != nil {
			return platform, nil, e
		}
	}
	var result []sdkComponent
	for _, c := range platform.components {
		absent, err := c.missing(sdk)
		if err != nil {
			return platform, nil, err
		}
		if absent {
			result = append(result, c)
		}
	}
	return platform, result, nil
}

// SDKReady has no side effects and never fetches metadata.
func SDKReady(sdk string) (bool, error) {
	_, missing, err := sdkMissing(sdk)
	return err == nil && len(missing) == 0, err
}

func PlanSDK(ctx context.Context, sdk string) ([]Package, error) {
	return planSDKTarget(ctx, sdk, "", "")
}

func planSDKTarget(ctx context.Context, sdk, target, tag string) ([]Package, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	platform, missing, err := sdkMissingTarget(sdk, target, tag)
	if err != nil {
		return nil, err
	}
	result := make([]Package, 0, len(missing))
	indexes := map[string]*sdkIndex{}
	for _, c := range missing {
		address := sdkRepo + "repository2-3.xml"
		if c.key == "image" {
			address = platform.packageBase("image") + "sys-img2-3.xml"
		}
		index := indexes[address]
		if index == nil {
			data, err := sdkMetadata(ctx, address)
			if err != nil {
				return nil, err
			}
			index, err = sdkReadIndex(data, c.key == "image")
			if err != nil {
				return nil, err
			}
			indexes[address] = index
		}
		pkg, err := index.selectPackage(platform, c)
		if err != nil {
			return nil, err
		}
		for _, previous := range result {
			if pkg.LicenseID == previous.LicenseID && pkg.LicenseText != previous.LicenseText {
				return nil, errors.New("Google SDK 目录中的同名许可条款不一致，请重新检查")
			}
		}
		result = append(result, pkg)
	}
	return result, nil
}

// InstallSDK only accepts entries kept from PlanSDK after license confirmation.
// Each component is staged and published separately so retries keep completed work.
func InstallSDK(ctx context.Context, sdk, cache string, pkgs []Package, progress func(string, int64, int64)) error {
	return installSDKTarget(ctx, sdk, cache, "", "", pkgs, progress)
}

func installSDKTarget(ctx context.Context, sdk, cache, target, tag string, pkgs []Package, progress func(string, int64, int64)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p, missing, err := sdkMissingTarget(sdk, target, tag)
	if err != nil {
		return err
	}
	if !filepath.IsAbs(cache) {
		return errors.New("下载缓存目录必须为绝对路径")
	}
	// Validate the entire consented plan before creating cache files or
	// touching the SDK. Skip components another installer has since supplied.
	pending := make(map[string]sdkComponent)
	for _, c := range missing {
		pending[c.key] = c
	}
	var total, done int64
	seen := map[string]bool{}
	for _, pkg := range pkgs {
		if seen[pkg.Key] || !pkg.valid(p) {
			return errors.New("安装计划无效，请重新检查组件")
		}
		seen[pkg.Key] = true
		if _, ok := pending[pkg.Key]; ok {
			total += pkg.Size
		}
	}
	if total == 0 {
		return nil
	}
	lock, err := sdkInstallLock(cache)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = sdkSpace(cache, 2*total+1_000_000_000); err != nil {
		return err
	}
	if progress == nil {
		progress = func(string, int64, int64) {}
	}
	for _, pkg := range pkgs {
		if err := ctx.Err(); err != nil {
			return err
		}
		component, ok := pending[pkg.Key]
		if !ok {
			continue
		}
		absent, err := component.missing(sdk)
		if err != nil {
			return err
		}
		if !absent {
			done += pkg.Size
			continue
		}
		archive, err := sdkDownload(ctx, cache, pkg, func(label string, n, _ int64) {
			progress(label, done+n, total)
		})
		if err != nil {
			return fmt.Errorf("下载 %s 失败，%w", component.title, err)
		}
		done += pkg.Size
		progress("正在解压 "+component.title, done, total)
		if err = sdkUnpack(ctx, archive, sdk, component); err != nil {
			return fmt.Errorf("安装 %s 失败，%w", component.title, err)
		}
		_ = os.Remove(archive)
	}
	return ctx.Err()
}

// The macOS app in v2.1 uses the same lock. Neither version may consume the
// other installer's active download as a resumable checkpoint.
func sdkInstallLock(cache string) (*os.File, error) {
	if err := sdkDirectory(cache); err != nil {
		return nil, err
	}
	path := filepath.Join(cache, "install.lock")
	if info, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) && (err != nil || !info.Mode().IsRegular() || (runtime.GOOS == "darwin" && !macOwned(path, false))) {
		return nil, errors.New("下载缓存目录中的安装锁无效")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	info, statErr := os.Lstat(path)
	opened, openErr := f.Stat()
	if statErr != nil || openErr != nil || !info.Mode().IsRegular() || !os.SameFile(info, opened) || !TryLock(f) {
		f.Close()
		return nil, errors.New("无法取得安装锁，另一个启动台可能正在安装，请稍后重试")
	}
	return f, nil
}

// Within the user's home, reject intermediate links as well as a linked SDK
// or cache directory. Absolute external SDKs retain their configured root.
func sdkCheckPath(dir string) error {
	start := dir
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(dir, home+string(os.PathSeparator)) {
		start = home
	} else if i := strings.LastIndex(dir, "/Library/"); runtime.GOOS == "darwin" && i > 0 {
		// AppKit passes a canonical home path which may differ from $HOME.
		start = dir[:i]
	}
	for p := dir; ; p = filepath.Dir(p) {
		info, err := os.Lstat(p)
		if !errors.Is(err, os.ErrNotExist) && (err != nil || !info.IsDir() || (runtime.GOOS == "darwin" && !macOwned(p, true))) {
			return fmt.Errorf("安装目录 %s 存在符号链接或权限冲突，已停止写入", p)
		}
		if p == start || p == filepath.Dir(p) {
			return nil
		}
	}
}

func sdkDirectory(dir string) error {
	if err := sdkCheckPath(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	return sdkCheckPath(dir)
}
