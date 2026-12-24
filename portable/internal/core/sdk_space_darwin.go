package core

import (
	"fmt"
	"syscall"
)

// A native macOS install keeps the cache, SDK and AVDs in the user home.
func sdkSpace(dir string, required int64) error {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(dir, &stat); err != nil {
		return err
	}
	if stat.Bavail*uint64(stat.Bsize) < uint64(required) {
		return fmt.Errorf("磁盘空间不足，请预留至少 %.1f GB 可用空间后重试", float64(required)/1e9)
	}
	return nil
}
