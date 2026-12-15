package tray

import (
	"runtime"
	"testing"
	"unsafe"
)

func TestWindowsLayouts(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) == 8 && (unsafe.Sizeof(iconData{}) != 976 || unsafe.Sizeof(message{}) != 48 || unsafe.Sizeof(windowClass{}) != 72) {
		t.Fatal("unexpected Win64 structure layout")
	}
}

func TestTrayClickDispatch(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	calls, menus, opens := 0, 0, 0
	icon := Tray{actions: Actions{Toggle: func() { calls++ }, Open: func() { opens++ }}, showMenu: func(uintptr) { menus++ }}
	defer icon.cancelClick(0)
	icon.proc(0, wmIcon, 1, 0x205)
	if menus != 1 || calls != 0 {
		t.Fatal("right click did not exclusively request a menu")
	}
	icon.proc(0, wmIcon, 1, 0x201)
	icon.proc(0, wmIcon, 1, 0x202)
	first := icon.clickTimer
	if first == 0 || calls != 0 || opens != 0 {
		t.Fatal("single click did not wait for double-click detection")
	}
	icon.proc(0, wmIcon, 1, 0x203)
	icon.proc(0, wmIcon, 1, 0x202)
	icon.proc(0, wmTimer, first, 0)
	if calls != 0 || opens != 1 || icon.clickTimer != 0 {
		t.Fatal("double click must only open settings")
	}
	icon.proc(0, wmIcon, 1, 0x201)
	icon.proc(0, wmIcon, 1, 0x202)
	single := icon.clickTimer
	icon.proc(0, wmTimer, single, 0)
	icon.proc(0, wmTimer, single, 0)
	icon.proc(0, wmIcon, 2, 0x202)
	icon.menuOpen = true
	icon.proc(0, wmIcon, 1, 0x202)
	if calls != 1 || opens != 1 || icon.clickTimer != 0 {
		t.Fatalf("single click: toggles %d, opens %d", calls, opens)
	}
	icon.menuOpen = false
	icon.proc(0, wmIcon, 1, 0x202)
	icon.proc(0, wmIcon, 1, 0x202)
	if calls != 1 || opens != 2 || icon.clickTimer != 0 {
		t.Fatal("two quick releases must only open settings")
	}
}
