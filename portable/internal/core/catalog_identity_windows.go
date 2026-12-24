package core

// The macOS legacy layout requires an APFS directory identity.
func macIdentity(path string, directory bool) (int64, uint64, bool) {
	return 0, 0, false
}
