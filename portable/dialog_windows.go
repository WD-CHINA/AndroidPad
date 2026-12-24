package main

import (
	"syscall"
	"unsafe"
)

func showStartupError(s string) {
	title, _ := syscall.UTF16PtrFromString("AndroidPad")
	text, _ := syscall.UTF16PtrFromString(s)
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), 0x10)
}
