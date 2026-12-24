//go:build !darwin

package core

// Portable installations may span separate SDK, cache and AVD volumes.
func sdkSpace(_ string, _ int64) error { return nil }
