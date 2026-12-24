package core

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Host binds a native window to one verified emulator process. A PID on its
// own is insufficient because it can be reused while a dialog is open.
type Host struct {
	PID      int    `json:"pid"`
	Identity string `json:"identity"`
	ReadOnly bool   `json:"readOnly"`
	Hidden   bool   `json:"hidden"`
}

func (d *Devices) hostStatus(device *Device) {
	h, err := d.findHost(device.ID, device.Serial)
	device.Host = nil
	switch {
	case err != nil:
		device.State, device.Message, device.Serial = "blocked", err.Error(), ""
	case h == nil:
		if device.Serial != "" || device.State == "running" {
			device.State, device.Message, device.Serial = "blocked", "无法确认模拟器窗口所属进程，请刷新。", ""
		}
	case device.State == "blocked":
		// A single process does not resolve an ambiguous ADB route.
		device.Serial = ""
	default:
		device.Host = h
		switch {
		case h.ReadOnly:
			device.State, device.Message = "blocked", "只读实例占用中，退出后不会保留它的修改。"
		case h.Hidden:
			device.State, device.Message = "blocked", "设备已在后台运行，关闭后可启动独立窗口。"
		case device.Serial == "":
			device.State, device.Message = "starting", "正在等待 Android 就绪…"
		}
	}
}

func (d *Devices) checkHost(id string, expected Host, serial string) error {
	h, err := d.findHost(id, serial)
	if err != nil {
		return err
	}
	if h == nil || *h != expected {
		return errors.New("运行实例已变化，请刷新后重试。")
	}
	return nil
}

var errHost = errors.New("无法确认设备数据盘的占用进程，请稍后刷新。")

// macOS can have embedded and read-only instances not launched by this app.
// Inspect the actual data-disk lock, including when the launcher was reopened.
// A single deadline covers the entire lookup. Only a confirmed absence of
// owners (lsof exit 1 with empty output) can be interpreted as an idle lock.
func (d *Devices) findHost(id, serial string) (*Host, error) {
	if runtime.GOOS != "darwin" || d.number(id) == 0 {
		return nil, errHost
	}
	lock := filepath.Join(d.dir(id), "multiinstance.lock")
	if padAbsent(lock) {
		return nil, nil
	}
	fi, err := os.Lstat(lock)
	if err != nil || !fi.Mode().IsRegular() {
		return nil, errHost
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	query := func(path string, args ...string) (string, error) {
		c := exec.CommandContext(ctx, path, args...)
		c.Env = []string{"LANG=en_US.UTF-8", "LC_TIME=C", "PATH=/usr/bin:/bin:/usr/sbin:/sbin"}
		c.WaitDelay = 250 * time.Millisecond
		b, e := c.CombinedOutput()
		return strings.TrimSpace(string(b)), e
	}
	owners, err := query("/usr/sbin/lsof", "-nP", "-Fpfa", lock)
	if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 1 && owners == "" && ctx.Err() == nil {
		return nil, nil
	}
	pid, mode := lockOwner(owners)
	if err != nil || pid == 0 {
		return nil, errHost
	}
	p := strconv.Itoa(pid)
	// ps truncates comm unless it is the final column. Check the start
	// stamp on both reads and avoid splitting executable paths on spaces.
	meta, err := query("/bin/ps", "-ww", "-p", p, "-o", "lstart=", "-o", "comm=")
	if err != nil {
		return nil, errHost
	}
	command, err := query("/bin/ps", "-ww", "-p", p, "-o", "lstart=", "-o", "command=")
	if err != nil {
		return nil, errHost
	}
	h := d.identifyHost(id, pid, mode, meta, command)
	if h == nil {
		return nil, errHost
	}
	if serial != "" {
		ports, err := query("/usr/sbin/lsof", "-nP", "-a", "-p", p, "-iTCP", "-sTCP:LISTEN", "-Fn")
		if err != nil || !ownsConsole(ports, pid, serial) {
			return nil, errors.New("模拟器进程与设备连接不匹配，请刷新后重试。")
		}
	}
	return h, nil
}

func lockOwner(text string) (int, string) {
	pid, mode := 0, ""
	for _, s := range strings.Split(text, "\n") {
		switch {
		case strings.HasPrefix(s, "p"):
			if pid != 0 {
				return 0, ""
			}
			n, err := strconv.Atoi(s[1:])
			if err != nil || n <= 0 {
				return 0, ""
			}
			pid = n
		case s == "ar":
			mode = "r"
		case s == "au" || s == "aw":
			if mode == "" {
				mode = s[1:]
			}
		case !strings.HasPrefix(s, "f"):
			return 0, ""
		}
	}
	if mode == "" {
		return 0, ""
	}
	return pid, mode
}

func (d *Devices) identifyHost(id string, pid int, mode, meta, command string) *Host {
	const size = len(time.ANSIC)
	if len(meta) <= size || !strings.HasPrefix(command, meta[:size]) {
		return nil
	}
	stamp := meta[:size]
	if _, e := time.Parse(time.ANSIC, stamp); e != nil {
		return nil
	}
	exe := strings.TrimSpace(meta[size:])
	qemu := filepath.Join(d.sdk, "emulator", "qemu") + string(filepath.Separator)
	if exe != d.binary("emulator", "emulator") && !(strings.HasPrefix(exe, qemu) && strings.HasPrefix(filepath.Base(exe), "qemu-system-")) {
		return nil
	}
	h := Host{PID: pid, Identity: stamp, ReadOnly: mode == "r", Hidden: strings.Contains(filepath.Base(exe), "headless")}
	args := strings.Fields(command[size:])
	found := false
	for i, arg := range args {
		switch arg {
		case "-avd":
			if found || i+1 >= len(args) || args[i+1] != id {
				return nil
			}
			found = true
		case "@" + id:
			if found {
				return nil
			}
			found = true
		case "-no-window", "-qt-hide-window":
			h.Hidden = true
		case "-read-only":
			h.ReadOnly = true
		}
	}
	if !found {
		return nil
	}
	return &h
}

func ownsConsole(text string, pid int, serial string) bool {
	if !padSerial(serial) {
		return false
	}
	port := ":" + strings.TrimPrefix(serial, "emulator-")
	match := false
	for _, s := range strings.Split(text, "\n") {
		if strings.HasPrefix(s, "p") {
			match = s == "p"+strconv.Itoa(pid)
		}
		if match && strings.HasPrefix(s, "n") && strings.HasSuffix(s, port) {
			return true
		}
	}
	return false
}
