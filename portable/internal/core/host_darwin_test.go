package core

import (
	"context"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// Run the test binary from an isolated SDK, with a real disk-lock descriptor
// and a loopback listener. No SDK commands or user devices participate.
func TestHostFixtureProcess(t *testing.T) {
	if os.Getenv("ANDROIDPAD_TEST_HOST") == "1" {
		_, _ = io.Copy(io.Discard, os.Stdin)
	}
}

func TestNativeHostProbe(t *testing.T) {
	dir, e := filepath.EvalSymlinks(t.TempDir())
	padMust(t, e)
	d := NewDevices(filepath.Join(dir, "模拟 SDK"), filepath.Join(dir, "avd"), "arm64-v8a")
	d.mac = true
	id := "AndroidPad_2"
	lock := filepath.Join(d.dir(id), "multiinstance.lock")
	padTestWrite(t, lock, "")
	idle := Device{ID: id, State: "off"}
	d.hostStatus(&idle)
	if idle.State != "off" || idle.Host != nil {
		t.Fatal(idle)
	}
	active := Device{ID: id, State: "running", Serial: "emulator-5554"}
	d.hostStatus(&active)
	if active.State != "blocked" || active.Serial != "" || active.Host != nil {
		t.Fatal("ADB route with no owner", active)
	}
	f, e := os.OpenFile(lock, os.O_RDWR, 0)
	padMust(t, e)
	defer f.Close()
	d.hostStatus(&idle)
	if idle.State != "blocked" || idle.Host != nil {
		t.Fatal("accepted foreign process", idle)
	}

	ln, e := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	padMust(t, e)
	defer ln.Close()
	socket, e := ln.File()
	padMust(t, e)
	defer socket.Close()
	serial := "emulator-" + strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	exe := filepath.Join(d.sdk, "emulator", "qemu", "darwin-aarch64", "qemu-system-aarch64")
	bin, e := os.Executable()
	padMust(t, e)
	image, e := os.ReadFile(bin)
	padMust(t, e)
	padMust(t, os.MkdirAll(filepath.Dir(exe), 0700))
	padMust(t, os.WriteFile(exe, image, 0700))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, exe, "-test.run=^TestHostFixtureProcess$", "--", "-avd", id)
	c.Env = append(os.Environ(), "ANDROIDPAD_TEST_HOST=1")
	c.ExtraFiles = []*os.File{f, socket}
	in, e := c.StdinPipe()
	padMust(t, e)
	padMust(t, c.Start())
	defer c.Wait()
	defer in.Close()
	padMust(t, f.Close())

	active = Device{ID: id, State: "running", Serial: serial}
	d.hostStatus(&active)
	if active.Host == nil || active.Host.PID != c.Process.Pid || active.State != "running" || active.Serial != serial {
		t.Fatalf("missing simulated host %+v", active)
	}
	padMust(t, d.checkHost(id, *active.Host, serial))
	replaced := *active.Host
	replaced.Identity = "previous process"
	if d.checkHost(id, replaced, serial) == nil {
		t.Fatal("accepted replaced owner")
	}
	if d.checkHost(id, *active.Host, "emulator-1") == nil {
		t.Fatal("accepted unrelated console")
	}
}
