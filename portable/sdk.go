package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// Package is a server-side plan entry. The browser can display the terms, but
// cannot supply the download URL, checksum or destination of an installation.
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
		{"image", "Google Play 系统镜像 · API 36.1", "system-images/android-36.1/google_apis_playstore/" + p.abi, []string{"system.img", "vendor.img", "kernel-ranchu", "ramdisk.img"}},
	}
	return p, nil
}

func (c sdkComponent) check(root string) error {
	for _, name := range c.files {
		file := filepath.Join(root, filepath.FromSlash(name))
		info, err := os.Stat(file)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 ||
			(runtime.GOOS != "windows" && c.key != "image" && info.Mode().Perm()&0111 == 0) {
			return fmt.Errorf("缺少有效的 %s", file)
		}
	}
	return nil
}

func (c sdkComponent) missing(sdk string) (bool, error) {
	dir := filepath.Join(sdk, filepath.FromSlash(c.dir))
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
	platform, err := sdkTarget(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return platform, nil, err
	}
	if !filepath.IsAbs(sdk) {
		return platform, nil, errors.New("SDK 目录必须为绝对路径")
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
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	platform, missing, err := sdkMissing(sdk)
	if err != nil {
		return nil, err
	}
	result := make([]Package, 0, len(missing))
	indexes := map[string]*sdkIndex{}
	for _, c := range missing {
		address := sdkRepo + "repository2-3.xml"
		if c.key == "image" {
			address = sdkImages + "sys-img2-3.xml"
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
		result = append(result, pkg)
	}
	return result, nil
}

// InstallSDK only accepts entries kept from PlanSDK after license confirmation.
// Each component is staged and published separately so retries keep completed work.
func InstallSDK(ctx context.Context, sdk, cache string, pkgs []Package, progress func(string, int64, int64)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p, _, err := sdkMissing(sdk)
	if err != nil {
		return err
	}
	if !filepath.IsAbs(cache) {
		return errors.New("下载缓存目录必须为绝对路径")
	}
	if progress == nil {
		progress = func(string, int64, int64) {}
	}
	for _, pkg := range pkgs {
		if err := ctx.Err(); err != nil {
			return err
		}
		var component sdkComponent
		for _, c := range p.components {
			if c.key == pkg.Key {
				component = c
				break
			}
		}
		if component.key == "" || !pkg.valid(p) {
			return errors.New("安装计划无效，请重新检查组件")
		}
		absent, err := component.missing(sdk)
		if err != nil {
			return err
		}
		if !absent {
			continue
		}
		if err = sdkDirectory(cache); err != nil {
			return err
		}
		archive, err := sdkDownload(ctx, cache, pkg, progress)
		if err != nil {
			return fmt.Errorf("下载 %s 失败，%w", component.title, err)
		}
		progress("正在解压 "+component.title, pkg.Size, pkg.Size)
		if err = sdkUnpack(ctx, archive, sdk, component); err != nil {
			return fmt.Errorf("安装 %s 失败，%w", component.title, err)
		}
		// A verified cache entry is no longer needed after publication.
		_ = os.Remove(archive)
	}
	return ctx.Err()
}

// Check each directory in the SDK tree before publishing a component.
func sdkDirectory(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("不能向链接或普通文件写入 SDK，%s", dir)
	}
	return nil
}
