//go:build darwin || linux

package core

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func macCatalog(t *testing.T) *Devices {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	padMust(t, err)
	home := filepath.Join(root, "安装 Test")
	d := NewDevices(filepath.Join(home, "Library", "Android", "sdk"), filepath.Join(home, ".android", "avd"), "arm64-v8a")
	d.mac = true
	padTestWrite(t, filepath.Join(d.sdk, d.image(), "system.img"), "image fixture")
	return d
}

func TestMacCatalogBootstrap(t *testing.T) {
	d := macCatalog(t)
	entry := d.entry(macPrimary)
	dir := filepath.Join(d.home, "Medium_Phone.avd")
	img := filepath.Join(d.sdk, d.image(), "system.img")
	if ok, err := d.PrimaryExists(); ok || err != nil || !padAbsent(d.home) {
		t.Fatalf("non-empty initial state: %t %v", ok, err)
	}
	padMust(t, os.Remove(img))
	if d.EnsurePrimary() == nil || !padAbsent(d.home) {
		t.Fatal("incomplete SDK left a device")
	}
	padTestWrite(t, img, "fixture")
	redirect := filepath.Join(filepath.Dir(filepath.Dir(d.home)), "unrelated")
	padMust(t, os.Mkdir(redirect, 0700))
	padMust(t, os.Symlink(redirect, filepath.Dir(d.home)))
	if d.EnsurePrimary() == nil || !padAbsent(filepath.Join(redirect, "avd")) {
		t.Fatal("followed symlinked AVD parent")
	}
	padMust(t, os.Remove(filepath.Dir(d.home)))
	padMust(t, d.EnsurePrimary())
	reg := padIni(entry)
	if reg["path"] != dir || reg["path.rel"] != "avd/Medium_Phone.avd" || !padAbsent(d.entry(padPrimary)) {
		t.Fatalf("incompatible macOS registration %v", reg)
	}
	config := filepath.Join(dir, "config.ini")
	cfg := padIni(config)
	if cfg["AvdId"] != macPrimary || cfg["image.sysdir.1"] != d.image() || cfg["tag.id"] != "google_apis_playstore" || cfg["PlayStore.enabled"] != "true" || cfg["abi.type"] != "arm64-v8a" {
		t.Fatal("primary settings mismatch")
	}
	files, err := os.ReadDir(dir)
	padMust(t, err)
	if len(files) != 1 || files[0].Name() != "config.ini" {
		t.Fatal("expected clean primary")
	}
	disk := filepath.Join(dir, "userdata-qemu.img.qcow2")
	padTestWrite(t, disk, "preserve")
	text := strings.Replace(string(ReadSmallFile(config)), "hw.ramSize=2048", "hw.ramSize=2560", 1) + "sdcard.path=PRIVATE\ndisk.dataPartition.path=PRIVATE\nandroidid=PRIVATE\n"
	padTestWrite(t, config, text)
	if d.Action(macPrimary, "remove", "") == nil || d.Create("bad\nlabel") == nil {
		t.Fatal("allowed unsafe action")
	}
	padMust(t, d.Create("独立设备"))
	id := "AndroidPad_2"
	extra := d.dir(id)
	secondary := filepath.Join(extra, "config.ini")
	metadata := string(ReadSmallFile(filepath.Join(extra, macOwnerFile)))
	if strings.Contains(string(ReadSmallFile(secondary)), "PRIVATE") || padIni(secondary)["hw.ramSize"] != "2560" || !padAbsent(filepath.Join(extra, filepath.Base(disk))) {
		t.Fatal("inherited private data or lost device properties")
	}
	before := string(ReadSmallFile(secondary))
	padMust(t, d.Action(id, "rename", "新名字"))
	padMust(t, d.Action(macPrimary, "rename", "主设备"))
	records, err := d.records()
	padMust(t, err)
	if len(records) != 2 || records[0].ID != macPrimary || records[0].Name != "主设备" || records[1].ID != id || records[1].Name != "新名字" {
		t.Fatalf("incorrect records %#v", records)
	}
	if before != string(ReadSmallFile(secondary)) || metadata != string(ReadSmallFile(filepath.Join(extra, macOwnerFile))) {
		t.Fatal("rename rewrote original config or marker")
	}
	padMust(t, os.Remove(img))
	padMust(t, d.EnsurePrimary())
	if string(ReadSmallFile(config)) != text || string(ReadSmallFile(disk)) != "preserve" {
		t.Fatal("modified original settings or disk")
	}
}

func TestMacCatalogOldStudioAndOrphans(t *testing.T) {
	d := macCatalog(t)
	entry := d.entry(macPrimary)
	dir := d.dir(macPrimary)
	cfg := filepath.Join(dir, "config.ini")
	padTestWrite(t, cfg, "AvdId="+macPrimary+"\n")
	full := filepath.Join(d.home, macPrimary+".avd")
	custom := filepath.Join(d.home, "Studio original.avd")
	for _, next := range []string{full, custom} {
		if d.EnsurePrimary() == nil || !padAbsent(entry) {
			t.Fatal("overwrote orphan", dir)
		}
		padMust(t, os.Rename(dir, next))
		dir = next
	}
	if d.EnsurePrimary() == nil || !padAbsent(entry) {
		t.Fatal("orphaned custom data unprotected")
	}
	for _, value := range []string{"path=relative", "path=" + dir + "\npath=" + dir, "path=" + full} {
		padTestWrite(t, entry, value)
		if d.EnsurePrimary() == nil || string(ReadSmallFile(entry)) != value {
			t.Fatal("replaced invalid registration", value)
		}
	}
	padTestWrite(t, entry, "path="+dir+"\n")
	padMust(t, d.EnsurePrimary())
	if d.dir(macPrimary) != dir || !padAbsent(filepath.Join(dir, padMarker)) {
		t.Fatal("rewrote custom Studio registration")
	}
	padTestWrite(t, filepath.Join(dir, "config.ini"), "AvdId=Other\n")
	if d.EnsurePrimary() == nil {
		t.Fatal("accepted foreign config")
	}
	padMust(t, os.Remove(entry))
	padMust(t, os.Symlink(full, entry))
	if d.EnsurePrimary() == nil {
		t.Fatal("replaced dangling registration")
	}
	padMust(t, os.Remove(entry))
	padTestWrite(t, d.entry("Other"), "path.rel=avd/Medium_Phone.avd\n")
	if d.EnsurePrimary() == nil {
		t.Fatal("reused another device's directory")
	}
}

func TestMacCatalogLegacyMarker(t *testing.T) {
	d := macCatalog(t)
	padMust(t, d.EnsurePrimary())
	id := "AndroidPad_2"
	dir := d.dir(id)
	marker := filepath.Join(dir, macOwnerFile)
	cfg := filepath.Join(dir, "config.ini")
	// A legacy fixture with neither a JSON label nor any new metadata.
	padTestWrite(t, cfg, "AvdId="+id+"\navd.ini.displayname=保留名称\n")
	padTestWrite(t, d.entry(id), "path="+dir+"\npath.rel=avd/"+id+".avd\n")
	_, ino, _ := macIdentity(dir, true)
	text := fmt.Sprintf("local.androidpad.mediumphone\n%s\n7777-%d\n", id, ino)
	padTestWrite(t, marker, text)
	r, err := d.record(id)
	padMust(t, err)
	if r.Name != "保留名称" || !padAbsent(filepath.Join(dir, padMarker)) {
		t.Fatal("lost legacy name or touched disk on discovery")
	}
	for _, bad := range []string{"AndroidPad_02", "AndroidPad_2/../Medium_Phone", padPrimary} {
		if d.number(bad) != 0 || d.recoverableRemove(bad) == nil {
			t.Fatal("unsafe id", bad)
		}
	}
	for _, bad := range []string{strings.Replace(text, "7777-", "7777-0", 1), strings.Replace(text, id, "AndroidPad_3", 1), text + "trailing"} {
		padTestWrite(t, marker, bad)
		if _, err := d.record(id); err == nil {
			t.Fatal("accepted corrupt marker")
		}
	}
	padTestWrite(t, marker, text)
	padMust(t, os.Symlink(filepath.Join(d.home, "missing"), d.entry("AndroidPad_3")))
	padMust(t, d.Create("第三台"))
	padMust(t, os.Remove(cfg))
	padMust(t, os.Symlink(filepath.Join(d.dir(macPrimary), "config.ini"), cfg))
	records, err := d.records()
	padMust(t, err)
	if len(records) != 2 || records[1].ID != "AndroidPad_4" {
		t.Fatalf("linked config or reservation mishandled: %#v", records)
	}
	padMust(t, os.Remove(cfg))
	padTestWrite(t, cfg, "AvdId="+id+"\n")
	padMust(t, os.Link(marker, filepath.Join(d.home, "linked-marker")))
	if _, err := d.record(id); err == nil {
		t.Fatal("accepted hard-linked marker")
	}
}

func TestMacCatalogRecoverableRemoval(t *testing.T) {
	d := macCatalog(t)
	padMust(t, d.EnsurePrimary())
	padMust(t, d.Create("二"))
	id := "AndroidPad_2"
	dir := d.dir(id)
	padTestWrite(t, filepath.Join(dir, "userdata-qemu.img"), "fixture")
	f, err := os.Create(filepath.Join(dir, "multiinstance.lock"))
	padMust(t, err)
	if !TryLock(f) {
		t.Fatal("fixture lock failed")
	}
	if d.recoverableRemove(id) == nil {
		t.Fatal("removed running device")
	}
	padMust(t, f.Close())
	root := filepath.Join(d.home, "AndroidPad-Recovery")
	padMust(t, os.Symlink(t.TempDir(), root))
	if d.recoverableRemove(id) == nil || padAbsent(d.entry(id)) || d.RemovedBox != "" {
		t.Fatal("accepted linked recovery directory")
	}
	padMust(t, os.Remove(root))
	padMust(t, d.recoverableRemove(id))
	box := d.RemovedBox
	if filepath.Dir(box) != root || !padAbsent(dir) || !padAbsent(d.entry(id)) || padAbsent(filepath.Join(box, id+".ini")) ||
		string(ReadSmallFile(filepath.Join(box, id+".avd", "userdata-qemu.img"))) != "fixture" {
		t.Fatalf("recovery state invalid: %q", box)
	}
	if ok, err := d.PrimaryExists(); !ok || err != nil {
		t.Fatal("primary no longer valid", err)
	}
}
