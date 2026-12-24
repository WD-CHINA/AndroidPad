package core

import (
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The temporary emulator wrapper execs this test as QEMU. Hold a real file
// lock and a loopback port for lsof, but never accept or send any traffic.
// All communication with the fake adb goes through files in the temporary SDK.
func TestLifecycleEmulator(t *testing.T) {
	if os.Getenv("ANDROIDPAD_LIFECYCLE") != "fixture" || !strings.HasPrefix(filepath.Base(os.Args[0]), "qemu-system-") {
		return
	}
	sdk := os.Getenv("ANDROID_SDK_ROOT")
	if len(os.Args) < 5 || os.Args[3] != "-avd" {
		t.Fatal("missing AVD argument")
	}
	id := os.Args[4]
	dir := padIni(filepath.Join(os.Getenv("ANDROID_AVD_HOME"), id+".ini"))["path"]
	f, err := os.OpenFile(filepath.Join(dir, "multiinstance.lock"), os.O_CREATE|os.O_RDWR, 0600)
	padMust(t, err)
	defer f.Close()
	if !TryLock(f) {
		t.Fatal("duplicate launch")
	}
	ln, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	padMust(t, err)
	defer ln.Close()
	route := filepath.Join(sdk, "emulator-"+strconv.Itoa(ln.Addr().(*net.TCPAddr).Port))
	padTestWrite(t, route, id+"\n")
	defer os.Remove(route)
	for until := time.Now().Add(time.Minute); time.Now().Before(until); time.Sleep(25 * time.Millisecond) {
		if !padAbsent(route+".stop") || !padAbsent(filepath.Join(sdk, "cleanup")) || padAbsent(route) {
			return
		}
	}
	t.Fatal("fixture shutdown timed out")
}

const lifecycleADB = `#!/bin/sh
set -eu
cd "$ANDROID_SDK_ROOT"
if [ "$1" = devices ]; then
  echo 'List of devices attached'
  if [ -f no-routes ]; then exit 0; fi
  for f in emulator-*; do
    case "$f" in *.stop) continue;; esac
    if [ -f "$f" ]; then echo "$f device"; fi
  done
  exit 0
fi
[ "$1" = -s ]
serial=$2
read -r id < "$serial"
shift 2
case "$*" in
  "emu avd name") echo "$id"; echo OK ;;
  "emu avd path")
    if [ -f no-path ]; then exit 1; fi
    if [ -f conflict ]; then echo "/other/$id.avd"; echo OK; exit 0; fi
    /usr/bin/sed -n 's/^path=//p' "$ANDROID_AVD_HOME/$id.ini"; echo OK ;;
  "shell getprop sys.boot_completed") echo 1 ;;
  "shell am start "*) echo "$id $*" >> opened; echo 'Starting: fixture' ;;
  "emu kill") : > "$serial.stop"; echo OK ;;
  *) exit 2 ;;
esac
`

func TestMacManagerLifecycle(t *testing.T) {
	home := t.TempDir()
	m := NewMac(home)
	sdk := m.sdk
	platform, err := sdkTarget(runtime.GOOS, runtime.GOARCH)
	padMust(t, err)
	exe, err := os.Executable()
	padMust(t, err)
	image, err := os.ReadFile(exe)
	padMust(t, err)
	for _, part := range platform.components {
		for _, file := range part.files {
			target := filepath.Join(sdk, part.dir, file)
			padTestWrite(t, target, "fixture")
			if strings.HasPrefix(filepath.Base(file), "qemu-system-") {
				padMust(t, os.WriteFile(target, image, 0700))
			}
		}
	}
	padTestWrite(t, filepath.Join(sdk, "emulator", "emulator"), `#!/bin/sh
export ANDROIDPAD_LIFECYCLE=fixture GORACE=atexit_sleep_ms=0
exec "$ANDROID_SDK_ROOT"/emulator/qemu/*/qemu-system-* -test.run='^TestLifecycleEmulator$' -- "$@"
`)
	padTestWrite(t, filepath.Join(sdk, "platform-tools", "adb"), lifecycleADB)
	if ready, e := SDKReady(sdk); e != nil || !ready {
		t.Fatalf("fixture missing %v", e)
	}
	if e := sdkSpace(sdk, 4_000_000_000); e != nil {
		t.Skip(e)
	}
	const second = "AndroidPad_2"
	t.Cleanup(func() {
		padTestWrite(t, filepath.Join(sdk, "cleanup"), "")
		for until := time.Now().Add(4 * time.Second); time.Now().Before(until); time.Sleep(25 * time.Millisecond) {
			if m.devices.run(macPrimary).PID == 0 && m.devices.run(second).PID == 0 {
				return
			}
		}
		t.Error("fixture did not exit")
	})

	m.Resume()
	for until := time.Now().Add(12 * time.Second); m.Snapshot().Phase == "checking" && time.Now().Before(until); {
		time.Sleep(25 * time.Millisecond)
	}
	if s := m.Snapshot(); s.Phase != "ready" || !s.CreateDevice || len(s.Devices) != 1 || s.Detail != "" {
		t.Fatalf("first launch %+v", s)
	}
	waitRunning := func(n int) []Device {
		t.Helper()
		for until := time.Now().Add(12 * time.Second); time.Now().Before(until); time.Sleep(100 * time.Millisecond) {
			m.Refresh()
			list := m.Snapshot().Devices
			if len(list) == n && list[n-1].State == "running" {
				return list
			}
		}
		t.Fatalf("did not start %d: %+v", n, m.Snapshot())
		return nil
	}
	primary := waitRunning(1)[0]
	disk := filepath.Join(primary.Directory, "userdata-qemu.img.qcow2")
	padTestWrite(t, disk, "primary data")
	if opened := string(ReadSmallFile(filepath.Join(sdk, "opened"))); !strings.HasPrefix(opened, macPrimary+" ") || !strings.Contains(opened, "com.android.vending") {
		t.Fatal("first launch did not open Play", opened, m.Snapshot())
	}
	padMust(t, m.Action(Request{Action: "create", Name: "第二台"}))
	padMust(t, m.Action(Request{Action: "startAll"}))
	list := waitRunning(2)
	if len(list) != 2 || list[0].ID != macPrimary || list[1].ID != second || list[0].Serial == list[1].Serial {
		t.Fatal(list)
	}
	for _, d := range list {
		win, e := m.Window(d.ID)
		if e != nil || d.Host == nil || win.Host == nil || *win.Host != *d.Host || d.State != "running" || !padSerial(d.Serial) {
			t.Fatal("window mismatch", d, win, e)
		}
	}
	resumed := NewMac(home)
	resumed.Resume()
	if s := resumed.Snapshot(); s.Phase != "ready" || s.CreateDevice || len(s.Devices) != 2 {
		t.Fatal("resume", s)
	}
	resumed.Refresh()
	for i, d := range resumed.Snapshot().Devices {
		if d.Host == nil || *d.Host != *list[i].Host || d.Serial != list[i].Serial {
			t.Fatal("changed owner", d)
		}
	}
	if resumed.Action(Request{Action: "stop", ID: second}) == nil || resumed.Action(Request{Action: "stop", ID: second, Host: list[0].Host}) == nil {
		t.Fatal("accepted missing or stale confirmation")
	}
	// An ADB outage must not turn a verified window into a foreign lock.
	for _, scenario := range []string{"no-routes", "no-path"} {
		outage := filepath.Join(sdk, scenario)
		padTestWrite(t, outage, "1")
		resumed.Refresh()
		for i, d := range resumed.Snapshot().Devices {
			if d.Host == nil || *d.Host != *list[i].Host || d.State != "starting" || d.Serial != "" {
				t.Fatal("lost window while ADB was unavailable", d)
			}
		}
		if resumed.Action(Request{Action: "stop", ID: second, Host: list[1].Host}) == nil {
			t.Fatal("approved a shutdown without an ADB route")
		}
		padMust(t, os.Remove(outage))
	}
	conflict := filepath.Join(sdk, "conflict")
	padTestWrite(t, conflict, "1")
	resumed.Refresh()
	for _, d := range resumed.Snapshot().Devices {
		if d.Host != nil || d.State != "blocked" || d.Serial != "" {
			t.Fatal("accepted foreign data directory", d)
		}
	}
	padMust(t, os.Remove(conflict))
	// Simulate a stale ADB mapping. Names and paths still match, but neither
	// process owns the console port now reported for that AVD.
	for i, d := range list {
		padTestWrite(t, filepath.Join(sdk, d.Serial), list[1-i].ID+"\n")
	}
	if resumed.Action(Request{Action: "stop", ID: second, Host: list[1].Host}) == nil {
		t.Fatal("accepted swapped ports")
	}
	for _, d := range list {
		padTestWrite(t, filepath.Join(sdk, d.Serial), d.ID+"\n")
	}
	padMust(t, resumed.Action(Request{Action: "stopAll", Targets: map[string]Host{second: *list[1].Host}}))
	after := resumed.Snapshot().Devices
	if len(after) != 2 || after[0].State != "running" || after[1].State != "off" {
		t.Fatal("incorrect batch targets", after)
	}
	if resumed.Action(Request{Action: "restart", ID: macPrimary, Host: list[1].Host}) == nil {
		t.Fatal("accepted stale restart confirmation")
	}
	padMust(t, resumed.Action(Request{Action: "restart", ID: macPrimary, Host: list[0].Host}))
	for until := time.Now().Add(8 * time.Second); resumed.Snapshot().Devices[0].State != "running" && time.Now().Before(until); {
		time.Sleep(100 * time.Millisecond)
		resumed.Refresh()
	}
	latest := resumed.Snapshot().Devices[0]
	if latest.State != "running" || latest.Host == nil || *latest.Host == *list[0].Host {
		t.Fatal("restart", latest)
	}
	padMust(t, resumed.Action(Request{Action: "stop", ID: macPrimary, Host: latest.Host}))
	if string(ReadSmallFile(disk)) != "primary data" || !padAbsent(filepath.Join(list[1].Directory, filepath.Base(disk))) {
		t.Fatal("primary disk changed or copied")
	}
	if resumed.Snapshot().Devices[0].State != "off" {
		t.Fatal("primary still active")
	}
}
