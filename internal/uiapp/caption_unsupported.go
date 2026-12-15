//go:build !windows

package uiapp

func observeCaption(uintptr) (minimize, closeButton func() bool) {
	return func() bool { return false }, func() bool { return true }
}
