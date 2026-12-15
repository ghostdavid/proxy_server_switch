package uiapp

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wmNCLButtonUp = 0x00A2
	wmNCDestroy   = 0x0082
	htMinButton   = 8
	htClose       = 20
)

type captionClick struct{ button uintptr }

// MyGo sends the system command synchronously while handling the caption child's mouse-up.
func (c *captionClick) dispatch(msg, hit uintptr, next func() uintptr) uintptr {
	if msg != wmNCLButtonUp || (hit != htMinButton && hit != htClose) {
		return next()
	}
	previous := c.button
	c.button = hit
	defer func() { c.button = previous }()
	return next()
}

func observeCaption(parent uintptr) (minimize, closeButton func() bool) {
	var click captionClick
	controls := windows.NewLazySystemDLL("comctl32.dll")
	install := controls.NewProc("SetWindowSubclass")
	remove := controls.NewProc("RemoveWindowSubclass")
	forward := controls.NewProc("DefSubclassProc")
	var callback uintptr
	callback = windows.NewCallback(func(hwnd, msg, wp, lp, id, data uintptr) uintptr {
		if msg == wmNCDestroy {
			remove.Call(hwnd, callback, id)
		}
		return click.dispatch(msg, wp, func() uintptr {
			result, _, _ := forward.Call(hwnd, msg, wp, lp)
			return result
		})
	})
	find := windows.NewLazySystemDLL("user32.dll").NewProc("FindWindowExW")
	class, _ := windows.UTF16PtrFromString("MyGoCaption")
	var child uintptr
	installed := false
	for parent != 0 {
		child, _, _ = find.Call(parent, child, uintptr(unsafe.Pointer(class)), 0)
		if child == 0 {
			break
		}
		if ok, _, _ := install.Call(child, callback, 1, 0); ok != 0 {
			installed = true
		}
	}
	return func() bool { return click.button == htMinButton }, func() bool { return !installed || click.button == htClose }
}
