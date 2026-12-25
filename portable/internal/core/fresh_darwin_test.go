package core

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Run manually against a disposable SDK that contains the official ARM64
// Android 11 AOSP image and the emulator tools.
func TestFreshDeviceHeadless(t *testing.T) {
	sdk := os.Getenv("ANDROIDPAD_TEST_FRESH_SDK")
	if sdk == "" {
		t.Skip("requires a disposable Android SDK")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	padMust(t, err)
	d := NewDevices(sdk, filepath.Join(root, "avd"), "arm64-v8a")
	d.mac = true
	const target = "aosp-android-30"
	padMust(t, d.verifyFreshImage(context.Background(), target, "83"))
	if !padAbsent(d.home) {
		t.Fatal("probe changed the device catalog")
	}
	t.Log("fresh Android 11 AOSP boot matched WebView 83")
	if err := d.verifyFreshImage(context.Background(), target, "99"); err == nil || !strings.Contains(err.Error(), "83.0.4103.120") {
		t.Fatalf("expected a mismatch with the observed system WebView: %v", err)
	}
	if !padAbsent(d.home) {
		t.Fatal("mismatched probe changed the device catalog")
	}
	t.Log("WebView 99 mismatch was rejected before device registration")
}

// This checks the actual installer from an empty image directory, using a
// cached copy of the official archive. The installer still verifies its hash.
func TestFreshInstallAndCreateHeadless(t *testing.T) {
	sdk := os.Getenv("ANDROIDPAD_TEST_EMPTY_SDK")
	archive := os.Getenv("ANDROIDPAD_TEST_AOSP_ARCHIVE")
	if sdk == "" || archive == "" {
		t.Skip("requires isolated tools and official SDK archive")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	padMust(t, err)
	m := NewMac(root)
	m.sdk = sdk
	m.devices.sdk = sdk
	m.cache = filepath.Join(root, "cache")
	spec := FreshDevice{Android: "android-30", WebView: "83"}
	packages, err := m.PlanFresh(spec)
	padMust(t, err)
	if len(packages) != 1 || packages[0].Key != "image" {
		t.Fatal("expected one missing AOSP image")
	}
	padMust(t, os.MkdirAll(m.cache, 0700))
	content, err := os.Open(archive)
	padMust(t, err)
	defer content.Close()
	file, err := os.OpenFile(filepath.Join(m.cache, "androidpad-"+packages[0].sha1+".part"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	padMust(t, err)
	_, err = io.Copy(file, content)
	padMust(t, err)
	padMust(t, file.Close())
	// The normal application already has its default image and primary
	// registration. Simulate the primary with test-only files.
	padTestWrite(t, filepath.Join(sdk, m.devices.image(), "system.img"), "isolated primary fixture")
	padMust(t, m.devices.EnsurePrimary())
	padMust(t, m.createFresh("Android 11 WebView 83", spec, true))
	id := "AndroidPad_2"
	cfg := padIni(filepath.Join(m.devices.dir(id), "config.ini"))
	if cfg["tag.id"] != "default" || cfg["target"] != "android-30" || !padAbsent(filepath.Join(m.devices.dir(id), "userdata-qemu.img")) {
		t.Fatal("creation did not publish an empty AOSP device")
	}
}

func TestProvisionWebViewReleaseHeadless(t *testing.T) {
	sdk := os.Getenv("ANDROIDPAD_TEST_FRESH_SDK")
	apkDir := os.Getenv("ANDROIDPAD_TEST_BROMITE_APKS")
	if sdk == "" || apkDir == "" {
		t.Skip("requires an isolated emulator SDK and an APK directory or network")
	}
	api := os.Getenv("ANDROIDPAD_TEST_WEBVIEW_API")
	if api == "" {
		api = "android-30"
	}
	sdk, err := filepath.EvalSymlinks(sdk)
	padMust(t, err)
	root, err := filepath.EvalSymlinks(t.TempDir())
	padMust(t, err)
	for _, major := range []string{"89", "99", "100"} {
		if only := os.Getenv("ANDROIDPAD_TEST_WEBVIEW_MAJOR"); only != "" && major != only {
			continue
		}
		t.Run(major, func(t *testing.T) {
			d := NewDevices(sdk, filepath.Join(root, "avd"), "arm64-v8a")
			d.mac = true
			release := webViewReleases[major]
			cache := filepath.Join(root, "cache")
			padMust(t, os.MkdirAll(cache, 0700))
			if apkDir != "network" {
				from := filepath.Join(apkDir, "bromite-"+release.version+".apk")
				dst := filepath.Join(cache, "webview-"+release.checksum+".apk")
				in, err := os.Open(from)
				padMust(t, err)
				defer in.Close()
				out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
				padMust(t, err)
				_, err = io.Copy(out, in)
				padMust(t, err)
				padMust(t, out.Close())
			}
			target, err := d.prepareWebViewImage(context.Background(), api, major, cache)
			padMust(t, err)
			_, folder, ok := derivedWebViewTarget(target)
			if !ok {
				t.Fatal("invalid derived image target", target)
			}
			defer os.RemoveAll(filepath.Join(sdk, "system-images", api, folder))
			if !padAbsent(d.home) {
				t.Fatal("probe changed the device catalog")
			}
			// This SDK and catalog belong to the test. Stub the preexisting
			// default image registration only if the lab has no default image.
			defaultImage := filepath.Join(sdk, d.image(), "system.img")
			if padAbsent(defaultImage) {
				padTestWrite(t, defaultImage, "isolated primary fixture")
			}
			padMust(t, d.createFromImage("WebView "+major, target, false))
			_, _, _, image := d.targetImage(target)
			entries, err := os.ReadDir(d.home)
			padMust(t, err)
			found := false
			for _, entry := range entries {
				if !entry.IsDir() || filepath.Ext(entry.Name()) != ".avd" {
					continue
				}
				dir := filepath.Join(d.home, entry.Name())
				cfg := padIni(filepath.Join(dir, "config.ini"))
				if cfg["image.sysdir.1"] != image {
					continue
				}
				if !padAbsent(filepath.Join(dir, "userdata-qemu.img")) || !padAbsent(filepath.Join(dir, "userdata-qemu.img.qcow2")) {
					t.Fatal("new AVD reused a userdata disk")
				}
				found = true
			}
			if !found {
				t.Fatal("prepared image was not registered")
			}
			t.Logf("fresh %s image booted with %s %s and registered an empty AVD", api, release.provider, release.version)
		})
	}
}

func TestCreateFreshWithBromiteHeadless(t *testing.T) {
	sdk := os.Getenv("ANDROIDPAD_TEST_INSTALLED_SDK")
	if sdk == "" {
		t.Skip("requires a disposable SDK with API 30 AOSP installed")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	padMust(t, err)
	manager := NewMac(root)
	manager.sdk = sdk
	manager.devices.sdk = sdk
	spec := FreshDevice{Android: "android-30", WebView: "99"}
	packages, err := manager.PlanFresh(spec)
	padMust(t, err)
	if len(packages) != 0 {
		t.Fatal("fixture SDK is missing components")
	}
	padMust(t, manager.createFresh("Android 11 - WebView 99", spec, false))
	dir := manager.devices.dir("AndroidPad_2")
	cfg := padIni(filepath.Join(dir, "config.ini"))
	parts := strings.Split(strings.Trim(cfg["image.sysdir.1"], "/"), "/")
	if len(parts) != 4 || !strings.HasPrefix(parts[2], "androidpad-webview-99-") || !derivedWebViewTag.MatchString(parts[2]) {
		t.Fatal("new AVD did not use a fresh WebView 99 image", cfg["image.sysdir.1"])
	}
	defer os.RemoveAll(filepath.Join(sdk, parts[0], parts[1], parts[2]))
	if cfg["PlayStore.enabled"] != "false" || !padAbsent(filepath.Join(dir, "userdata-qemu.img.qcow2")) {
		t.Fatal("fresh creation inherited guest data or Google Play")
	}
	t.Log("normal create path downloaded WebView 99, verified it and registered a new empty AVD")
}

func TestFreshPlayImageHeadless(t *testing.T) {
	sdk := os.Getenv("ANDROIDPAD_TEST_PLAY_SDK")
	if sdk == "" {
		t.Skip("requires a disposable SDK with its Google Play image")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	padMust(t, err)
	d := NewDevices(sdk, filepath.Join(root, "avd"), "arm64-v8a")
	d.mac = true
	padMust(t, d.verifyFreshImage(context.Background(), androidTarget, ""))
	if !padAbsent(d.home) {
		t.Fatal("probe changed the device catalog")
	}
	t.Log("fresh API 36.1 boot passed full SDK, Google Play and default WebView verification")
}
