//go:build darwin || linux

package core

import (
	"path/filepath"
	"testing"
)

func TestCreateMacDeviceWithOlderPlayImage(t *testing.T) {
	d := macCatalog(t)
	padMust(t, d.EnsurePrimary())
	padMust(t, d.Create("已有设备"))
	primary := filepath.Join(d.dir(d.primary()), "config.ini")
	secondary := filepath.Join(d.dir("AndroidPad_2"), "config.ini")
	beforePrimary, beforeSecondary := string(ReadSmallFile(primary)), string(ReadSmallFile(secondary))
	if err := d.createWithTarget("WebView 83 missing image", webView83Profile); err == nil {
		t.Fatal("accepted an unverified WebView 83 image")
	}
	const target = "android-30"
	if err := d.createWithTarget("测试设备", target); err == nil {
		t.Fatal("accepted a missing image")
	}
	for _, file := range []string{"system.img", "vendor.img", "ramdisk.img", "kernel-ranchu"} {
		padTestWrite(t, filepath.Join(d.sdk, d.playImage(target), file), "fixture")
	}

	padMust(t, d.createWithTarget("测试设备", target))
	const id = "AndroidPad_3"
	if _, err := d.record(id); err != nil {
		t.Fatal(err)
	}
	cfg := padIni(filepath.Join(d.dir(id), "config.ini"))
	if cfg["target"] != target || cfg["image.sysdir.1"] != d.playImage(target) || padIni(d.entry(id))["target"] != target {
		t.Fatal("new device did not record its selected image")
	}
	if beforePrimary != string(ReadSmallFile(primary)) || beforeSecondary != string(ReadSmallFile(secondary)) {
		t.Fatal("existing devices were modified")
	}
}

func TestWebView83PresetUsesAOSPConfiguration(t *testing.T) {
	d := macCatalog(t)
	data, err := d.settingsForTarget("AndroidPad_2", "WebView 83", webView83Profile)
	padMust(t, err)
	path := filepath.Join(t.TempDir(), "config.ini")
	padTestWrite(t, path, string(data))
	cfg := padIni(path)
	if cfg["PlayStore.enabled"] != "false" || cfg["tag.id"] != "default" ||
		cfg["target"] != "android-30" || cfg["image.sysdir.1"] != "system-images/android-30/default/arm64-v8a/" {
		t.Fatal("WebView 83 must use the isolated Android 11 AOSP image")
	}
}

func TestWebView89PresetUsesSeparateAOSPImage(t *testing.T) {
	d := macCatalog(t)
	data, err := d.settingsForTarget("AndroidPad_2", "Bromite WebView 89", webView89Profile)
	padMust(t, err)
	path := filepath.Join(t.TempDir(), "config.ini")
	padTestWrite(t, path, string(data))
	cfg := padIni(path)
	if cfg["PlayStore.enabled"] != "false" || cfg["tag.id"] != "default" ||
		cfg["target"] != "android-30" || cfg["image.sysdir.1"] != "system-images/android-30/androidpad-webview89/arm64-v8a/" {
		t.Fatal("WebView 89 must use the separately verified AOSP image")
	}
	if err := d.checkTarget(webView89Profile); err == nil {
		t.Fatal("accepted a missing WebView 89 image")
	}
}
