//go:build linux || darwin

package main

import (
	"os"
	"os/exec"
	"runtime"
	"syscall"
)

func padProcess(c *exec.Cmd, emulator bool) {
	if emulator {
		c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	}
}

func padAlive(pid int) bool {
	if pid < 1 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

// flock serializes independent managers. On Linux, emulator versions using
// POSIX record locks also need a separate fcntl probe.
func padLock(f *os.File) bool {
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return false
	}
	if runtime.GOOS == "linux" {
		return syscall.FcntlFlock(f.Fd(), syscall.F_SETLK, &syscall.Flock_t{Type: syscall.F_WRLCK}) == nil
	}
	return true
}
