package core

func macOwned(path string, dir bool) bool {
	_, _, ok := macIdentity(path, dir)
	return ok
}
