//go:build darwin || linux

package core

import (
	"os"
	"syscall"
)

func macIdentity(path string, directory bool) (dev int64, inode uint64, owned bool) {
	info, err := os.Lstat(path)
	if err != nil || (directory && !info.IsDir()) || (!directory && !info.Mode().IsRegular()) {
		return 0, 0, false
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(st.Uid) != os.Getuid() || (!directory && st.Nlink != 1) {
		return 0, 0, false
	}
	return int64(st.Dev), st.Ino, true
}
