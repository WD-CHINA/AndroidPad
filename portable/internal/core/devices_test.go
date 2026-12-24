package core

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func padTestWrite(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0700); err != nil {
		t.Fatal(err)
	}
}

func padFixture(t *testing.T, abi string) *Devices {
	t.Helper()
	root := t.TempDir()
	d := NewDevices(filepath.Join(root, "模拟 SDK"), filepath.Join(root, ".android", "avd"), abi)
	padTestWrite(t, filepath.Join(d.sdk, d.image(), "system.img"), "fixture")
	return d
}
func padMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestPortableCatalog(t *testing.T) {
	for _, abi := range []string{"arm64-v8a", "x86_64"} {
		t.Run(abi, func(t *testing.T) {
			d := padFixture(t, abi)
			if exists, e := d.PrimaryExists(); e != nil || exists || !padAbsent(d.home) {
				t.Fatalf("initial status %v, %v", exists, e)
			}
			padMust(t, d.EnsurePrimary())
			dir := d.dir(padPrimary)
			cfg := padIni(filepath.Join(dir, "config.ini"))
			if cfg["PlayStore.enabled"] != "true" || cfg["abi.type"] != abi || cfg["image.sysdir.1"] != d.image() {
				t.Fatal("image settings mismatch")
			}
			disk := filepath.Join(dir, "userdata-qemu.img")
			padTestWrite(t, disk, "original data")
			padMust(t, d.EnsurePrimary())
			if e := d.Action(padPrimary, "remove", ""); e == nil {
				t.Fatal("primary removable")
			}
			if e := d.Create("name\nsdcard.path=unsafe"); e == nil {
				t.Fatal("accepted multiline label")
			}
			padMust(t, d.Create("另一个账户"))
			second := "AndroidPad_2"
			if !padAbsent(filepath.Join(d.dir(second), "userdata-qemu.img")) {
				t.Fatal("copied data")
			}
			padMust(t, d.Action(second, "rename", "我的设备"))
			r, e := d.record(second)
			if e != nil || r.Name != "我的设备" {
				t.Fatalf("rename mismatch %v %v", r, e)
			}
			if string(ReadSmallFile(disk)) != "original data" {
				t.Fatal("changed primary")
			}
			for _, bad := range []string{"AndroidPad_0", "AndroidPad_02", "AndroidPad_2/../../", "AndroidPad_+2", "Other_2"} {
				if e := d.Action(bad, "remove", ""); e == nil {
					t.Fatal("unsafe ID", bad)
				}
			}
			padTestWrite(t, filepath.Join(d.dir(second), padMarker), "{}")
			if d.Action(second, "rename", "foreign") == nil || d.Action(second, "remove", "") == nil {
				t.Fatal("foreign marker accepted")
			}
		})
	}
}

func TestPortableConflicts(t *testing.T) {
	d := padFixture(t, "x86_64")
	p := filepath.Join(d.dir(padPrimary), "userdata-qemu.img")
	padTestWrite(t, p, "not owned")
	if d.EnsurePrimary() == nil || string(ReadSmallFile(p)) != "not owned" {
		t.Fatal("overwrote a foreign disk")
	}
	d = padFixture(t, "x86_64")
	padTestWrite(t, d.entry(padPrimary), "path=unrelated")
	if d.EnsurePrimary() == nil || !padAbsent(d.dir(padPrimary)) {
		t.Fatal("overwrote foreign entry")
	}
	d = padFixture(t, "x86_64")
	padMust(t, os.Remove(filepath.Join(d.sdk, d.image(), "system.img")))
	if d.EnsurePrimary() == nil || !padAbsent(d.home) {
		t.Fatal("incomplete SDK created AVD")
	}
	if runtime.GOOS == "windows" {
		return
	}
	d = padFixture(t, "x86_64")
	padMust(t, os.MkdirAll(d.home, 0700))
	padMust(t, os.Symlink(filepath.Join(t.TempDir(), "missing"), d.entry(padPrimary)))
	if d.EnsurePrimary() == nil {
		t.Fatal("accepted dangling symlink")
	}
}

// The scripts are confined to a disposable SDK. No command uses the system
// PATH to discover adb or the emulator, even when another device is attached.
func padFake(t *testing.T) *Devices {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake SDK executables are POSIX shell fixtures")
	}
	d := padFixture(t, "x86_64")
	padTestWrite(t, d.binary("platform-tools", "adb"), `#!/bin/sh
cd "$ANDROID_SDK_ROOT" || exit 1
echo "$*" >>calls
if [ "$1" = devices ]; then
 echo "List of devices attached"
 if [ -f serials ]; then cat serials; fi
 exit 0
fi
[ "$1" = "-s" ] || exit 2
s=$2
shift 2
case "$*" in
 "emu avd name") [ -f "$s" ] || exit 4; cat "$s"; echo OK ;;
 "emu avd path") if [ -f wrong-home ]; then echo "/other/$(cat "$s").avd"; else echo "$ANDROID_AVD_HOME/$(cat "$s").avd"; fi; echo OK ;;
 "emu kill") echo OK ;;
 "shell getprop sys.boot_completed") echo 1; if [ -f replace ]; then echo Other >"$s"; fi ;;
 "shell pm list packages com.openai.chatgpt") exit 0 ;;
 "shell pm path com.android.vending") echo "package:/fixture/play.apk" ;;
 "shell am start "*)
   case "$*" in
    *"-p com.openai.chatgpt") echo "Error: missing"; exit 1;;
    *) echo "Starting: fixture";;
   esac ;;
 *) exit 3;;
esac
`)
	padTestWrite(t, d.binary("emulator", "emulator"), `#!/bin/sh
echo "$*" >>"$ANDROID_SDK_ROOT/launches"
sleep 1
`)
	padMust(t, d.EnsurePrimary())
	padMust(t, d.Create("Test"))
	return d
}
func TestPortableRoutes(t *testing.T) {
	d := padFake(t)
	fake := func(name, body string) { padTestWrite(t, filepath.Join(d.sdk, name), body) }
	fake("serials", "physical-123 device\nemulator-5554 device\nemulator-5556 device\nemulator-5558 device\n")
	fake("emulator-5554", "AndroidPad_2\n")
	fake("emulator-5556", "AndroidPad_1\n")
	fake("emulator-5558", "AndroidPad_20\n")
	devices, e := d.List()
	padMust(t, e)
	if len(devices) != 2 || devices[0].Serial != "emulator-5556" || devices[1].Serial != "emulator-5554" || devices[1].State != "running" {
		t.Fatalf("wrong routes %#v", devices)
	}
	for _, action := range []string{"start", "play", "chat", "stop"} {
		padMust(t, d.Action("AndroidPad_2", action, ""))
	}
	if d.Action("AndroidPad_2", "remove", "") == nil || !padAbsent(filepath.Join(d.sdk, "launches")) {
		t.Fatal("touched running AVD")
	}
	calls := string(ReadSmallFile(filepath.Join(d.sdk, "calls")))
	if !strings.Contains(calls, "-s emulator-5554 emu kill") || !strings.Contains(calls, "market://details?id=com.openai.chatgpt") ||
		strings.Contains(calls, "physical-123") || strings.Contains(calls, "emulator-5558 shell") || strings.Contains(calls, "emulator-5556 emu kill") {
		t.Fatal(calls)
	}
	fake("emulator-5558", "AndroidPad_2\n")
	if d.Action("AndroidPad_2", "stop", "") == nil {
		t.Fatal("ambiguous name accepted")
	}
	fake("emulator-5558", "Other\n")
	fake("wrong-home", "yes")
	if d.Action("AndroidPad_2", "stop", "") == nil {
		t.Fatal("acted on identical ID from another AVD home")
	}
	padMust(t, os.Remove(filepath.Join(d.sdk, "wrong-home")))
	fake("replace", "yes")
	fake("calls", "")
	if d.Action("AndroidPad_2", "stop", "") == nil || strings.Contains(string(ReadSmallFile(filepath.Join(d.sdk, "calls"))), "emu kill") {
		t.Fatal("acted on new owner of serial")
	}
}

func TestPortableStartRemove(t *testing.T) {
	d := padFake(t)
	id := "AndroidPad_2"
	padMust(t, d.Action(id, "start", ""))
	reopened := NewDevices(d.sdk, d.home, d.abi)
	padMust(t, reopened.Action(id, "start", ""))
	if reopened.Action(id, "remove", "") == nil {
		t.Fatal("removed booting AVD")
	}
	if data := string(ReadSmallFile(filepath.Join(d.sdk, "launches"))); strings.Count(data, "-avd AndroidPad_2") != 1 {
		t.Fatal("duplicate launch", data)
	}
	deadline := time.Now().Add(5 * time.Second)
	for reopened.run(id).PID != 0 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	lock, err := os.Create(filepath.Join(d.dir(id), "multiinstance.lock"))
	padMust(t, err)
	if !TryLock(lock) {
		t.Fatal("fixture lock unavailable")
	}
	if d.Action(id, "remove", "") == nil {
		t.Fatal("removed locked AVD")
	}
	padMust(t, lock.Close())
	padTestWrite(t, filepath.Join(d.sdk, "serials"), "emulator-5554 offline\n")
	if d.Action(id, "remove", "") == nil {
		t.Fatal("removed AVD while route unavailable")
	}
	padTestWrite(t, filepath.Join(d.sdk, "serials"), "")
	padMust(t, d.Action(id, "remove", ""))
	files, e := os.ReadDir(filepath.Join(d.home, "AndroidPad-Recovery"))
	padMust(t, e)
	if len(files) != 1 {
		t.Fatal("missing recovery folder")
	}
	saved := filepath.Join(d.home, "AndroidPad-Recovery", files[0].Name())
	if padAbsent(filepath.Join(saved, id+".ini")) || padAbsent(filepath.Join(saved, id+".avd", padMarker)) || !padAbsent(d.dir(id)) {
		t.Fatal("registration and data not preserved together")
	}
}

func TestPortableEarlyFailure(t *testing.T) {
	d := padFake(t)
	padTestWrite(t, d.binary("emulator", "emulator"), "#!/bin/sh\necho startup-failed >&2\nexit 8\n")
	if e := d.Action(padPrimary, "start", ""); e == nil {
		t.Fatal("failed startup went unnoticed")
	}
	r := d.run(padPrimary)
	if !r.Failed || !strings.Contains(string(ReadSmallFile(r.Log)), "startup-failed") {
		t.Fatal("missing diagnostic log")
	}
}

func TestPortableStartBoth(t *testing.T) {
	d := padFake(t)
	padTestWrite(t, d.binary("emulator", "emulator"), `#!/bin/sh
echo "$*" >>"$ANDROID_SDK_ROOT/launches"
echo "emulator-5554 offline" >"$ANDROID_SDK_ROOT/serials"
sleep 1
`)
	padMust(t, d.StartAll())
	data := string(ReadSmallFile(filepath.Join(d.sdk, "launches")))
	if strings.Count(data, "-avd AndroidPad_1 ") != 1 || strings.Count(data, "-avd AndroidPad_2 ") != 1 {
		t.Fatal("expected two isolated launches", data)
	}
	state, err := d.List()
	padMust(t, err)
	if len(state) != 2 || state[0].State != "starting" || state[1].State != "starting" {
		t.Fatalf("unexpected state %v", state)
	}
	deadline := time.Now().Add(5 * time.Second)
	for (d.run(padPrimary).PID != 0 || d.run("AndroidPad_2").PID != 0) && time.Now().Before(deadline) {
		time.Sleep(40 * time.Millisecond)
	}
}

// The first-run wizard starts AndroidPad_1 before the user can create a
// second phone. ADB commonly reports the first phone as offline at that point.
func TestPortableFirstRunOffline(t *testing.T) {
	for _, tc := range []struct {
		name    string
		console bool
		batch   bool
	}{
		{"primary console online", true, true},
		{"primary console pending", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := padFake(t)
			serial := "emulator-5554"
			padTestWrite(t, filepath.Join(d.sdk, "serials"), serial+" offline\n")
			if tc.console {
				padTestWrite(t, filepath.Join(d.sdk, serial), padPrimary+"\n")
			}
			// An already running process stands in for the primary emulator.
			padMust(t, padJSON(filepath.Join(d.dir(padPrimary), padRunFile), padRun{PID: os.Getpid(), At: time.Now()}))
			list, err := d.List()
			padMust(t, err)
			if len(list) != 2 || list[0].State != "starting" || list[1].State != "off" || !list[1].RemoveBlocked {
				t.Fatalf("booting primary blocked secondary or allowed removal: %#v", list)
			}
			if tc.console && list[0].Serial != serial {
				t.Fatal("offline console route lost")
			}
			id := list[1].ID
			if d.Action(id, "remove", "") == nil {
				t.Fatal("allowed ambiguous removal")
			}
			if tc.batch {
				padMust(t, d.StartAll())
			} else {
				padMust(t, d.Action(id, "start", ""))
			}
			launches := string(ReadSmallFile(filepath.Join(d.sdk, "launches")))
			if strings.Contains(launches, padPrimary) || strings.Count(launches, id) != 1 {
				t.Fatalf("unexpected launches: %q", launches)
			}
			deadline := time.Now().Add(5 * time.Second)
			for d.run(id).PID != 0 && time.Now().Before(deadline) {
				time.Sleep(40 * time.Millisecond)
			}
		})
	}
}

func TestPortableOfflineGuard(t *testing.T) {
	d := padFake(t)
	id := "AndroidPad_2"
	padTestWrite(t, filepath.Join(d.sdk, "serials"), "emulator-5554 offline\n")
	padTestWrite(t, filepath.Join(d.sdk, "emulator-5554"), id+"\n")
	padMust(t, d.Action(id, "start", ""))
	if !padAbsent(filepath.Join(d.sdk, "launches")) {
		t.Fatal("launched duplicate offline device")
	}
	padMust(t, os.Remove(filepath.Join(d.sdk, "emulator-5554")))
	lock, err := os.Create(filepath.Join(d.dir(id), "multiinstance.lock"))
	padMust(t, err)
	if !TryLock(lock) {
		t.Fatal("fixture lock unavailable")
	}
	if d.Action(id, "start", "") == nil {
		t.Fatal("started a locked device")
	}
	padMust(t, lock.Close())
	padMust(t, os.Remove(d.binary("platform-tools", "adb")))
	if d.Action(id, "start", "") == nil || d.Action(id, "remove", "") == nil {
		t.Fatal("operation allowed when ADB unavailable")
	}
}
