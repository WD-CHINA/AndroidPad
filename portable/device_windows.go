package main

import (
	"os"
	"os/exec"
	"syscall"
	"unsafe"
)

func padProcess(c *exec.Cmd, emulator bool) {
	// CREATE_NO_WINDOW suppresses the console. Do not hide the Qt phone window.
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000, HideWindow: !emulator}
}

func padAlive(pid int) bool {
	if pid < 1 {
		return false
	}
	h, err := syscall.OpenProcess(0x1000, false, uint32(pid)) // PROCESS_QUERY_LIMITED_INFORMATION
	if err != nil {
		return err == syscall.ERROR_ACCESS_DENIED
	}
	defer syscall.CloseHandle(h)
	var code uint32
	return syscall.GetExitCodeProcess(h, &code) == nil && code == 259 // STILL_ACTIVE
}

var padLockFileEx = syscall.NewLazyDLL("kernel32.dll").NewProc("LockFileEx")

func padLock(f *os.File) bool {
	// LOCKFILE_EXCLUSIVE_LOCK | LOCKFILE_FAIL_IMMEDIATELY. Closing f releases the lock.
	var offset syscall.Overlapped
	ok, _, _ := padLockFileEx.Call(f.Fd(), 3, 0, 1, 0, uintptr(unsafe.Pointer(&offset)))
	return ok != 0
}
