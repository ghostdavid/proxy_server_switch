package tray

import (
	"fmt"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user        = windows.NewLazySystemDLL("user32.dll")
	notifyIcon  = windows.NewLazySystemDLL("shell32.dll").NewProc("Shell_NotifyIconW")
	postMessage = user.NewProc("PostMessageW")
	defaultProc = user.NewProc("DefWindowProcW")
	dispatch    = user.NewProc("DispatchMessageW")
	getMessage  = user.NewProc("GetMessageW")
)

const (
	wmIcon = 0x8001 + iota
	wmUpdate
	wmStop
	wmRetry
)

const (
	nimAdd       = 0
	nimModify    = 1
	nimDelete    = 2
	openSettings = 1
	exitApp      = 2
)

type point struct{ x, y int32 }
type message struct {
	wnd            uintptr
	id             uint32
	wParam, lParam uintptr
	time           uint32
	pos            point
	private        uint32
}
type windowClass struct {
	style                         uint32
	proc                          uintptr
	classExtra, windowExtra       int32
	instance, icon, cursor, brush uintptr
	menu, name                    *uint16
}
type iconData struct {
	size                uint32
	wnd                 uintptr
	id, flags, callback uint32
	icon                uintptr
	tip                 [128]uint16
	state, mask         uint32
	info                [256]uint16
	version             uint32
	title               [64]uint16
	infoFlags           uint32
	guid                windows.GUID
	balloon             uintptr
}

type Tray struct {
	mu      sync.Mutex
	wnd     uintptr
	enabled bool
	tip     string
	stopped bool
	done    chan struct{}

	icons          [2]uintptr
	taskbarCreated uintptr
	menuOpen       bool
	showMenu       func(uintptr)
	clickTimer     uintptr
	clickSequence  uintptr
	ignoreRelease  bool
	retry          *time.Timer
	attempts       int
	actions        Actions
}

func New(on, off []byte, title string, actions Actions) *Tray {
	t := &Tray{tip: title, actions: actions, done: make(chan struct{})}
	t.showMenu = t.popup
	go func() {
		defer close(t.done)
		if err := t.loop(on, off); err != nil {
			actions.Failed(err)
		}
	}()
	return t
}

func (t *Tray) Update(enabled bool, tip string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.stopped || (enabled == t.enabled && tip == t.tip) {
		return
	}
	t.enabled, t.tip = enabled, tip
	if t.wnd != 0 {
		postMessage.Call(t.wnd, wmUpdate, 0, 0)
	}
}

func (t *Tray) Close() {
	t.mu.Lock()
	t.stopped = true
	if t.wnd != 0 {
		postMessage.Call(t.wnd, wmStop, 0, 0)
	}
	t.mu.Unlock()
	select {
	case <-t.done:
	case <-time.After(500 * time.Millisecond):
	}
}

func utf16(s string) *uint16 {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		panic(err)
	}
	return p
}

// The hidden top-level window receives TaskbarCreated even when MyGo is hidden.
func (t *Tray) loop(on, off []byte) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for i, data := range [][]byte{off, on} {
		if len(data) == 0 {
			return fmt.Errorf("托盘图标为空")
		}
		icon, _, err := user.NewProc("CreateIconFromResourceEx").Call(uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 1, 0x30000, 32, 32, 0)
		if icon == 0 {
			return fmt.Errorf("创建托盘图标失败：%w", err)
		}
		t.icons[i] = icon
		defer user.NewProc("DestroyIcon").Call(icon)
	}
	var module windows.Handle
	if err := windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &module); err != nil {
		return err
	}
	class := windowClass{instance: uintptr(module), name: utf16("proxy_switch.tray"), proc: windows.NewCallback(t.proc)}
	atom, _, err := user.NewProc("RegisterClassW").Call(uintptr(unsafe.Pointer(&class)))
	if atom == 0 {
		return fmt.Errorf("注册托盘窗口失败：%w", err)
	}
	defer user.NewProc("UnregisterClassW").Call(atom, class.instance)
	t.taskbarCreated, _, err = user.NewProc("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(utf16("TaskbarCreated"))))
	if t.taskbarCreated == 0 {
		return err
	}
	hwnd, _, err := user.NewProc("CreateWindowExW").Call(0, atom, 0, 0x80000000, 0, 0, 0, 0, 0, 0, class.instance, 0)
	if hwnd == 0 {
		return fmt.Errorf("创建托盘窗口失败：%w", err)
	}
	defer user.NewProc("DestroyWindow").Call(hwnd)
	t.mu.Lock()
	if t.stopped {
		t.mu.Unlock()
		return nil
	}
	t.wnd = hwnd
	t.mu.Unlock()
	defer func() {
		t.mu.Lock()
		t.wnd = 0
		t.mu.Unlock()
		if t.retry != nil {
			t.retry.Stop()
		}
		d := iconData{wnd: hwnd, id: 1}
		d.size = uint32(unsafe.Sizeof(d))
		notifyIcon.Call(nimDelete, uintptr(unsafe.Pointer(&d)))
	}()
	t.publish(hwnd, nimAdd)
	var msg message
	for {
		r, _, err := getMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		switch int32(r) {
		case -1:
			return fmt.Errorf("接收托盘消息失败：%w", err)
		case 0:
			return nil
		}
		dispatch.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func (t *Tray) publish(hwnd, op uintptr) {
	t.mu.Lock()
	enabled, tip := t.enabled, t.tip
	t.mu.Unlock()
	d := iconData{wnd: hwnd, id: 1, callback: wmIcon, flags: 1 | 2 | 4, icon: t.icons[0]}
	d.size = uint32(unsafe.Sizeof(d))
	if enabled {
		d.icon = t.icons[1]
	}
	units, _ := windows.UTF16FromString(tip)
	copy(d.tip[:len(d.tip)-1], units)
	if t.retry != nil {
		t.retry.Stop()
		t.retry = nil
	}
	// Explorer can time out after adding the icon, or forget it before a modify.
	for _, command := range []uintptr{op, 1 - op} {
		if ok, _, _ := notifyIcon.Call(command, uintptr(unsafe.Pointer(&d))); ok != 0 {
			t.attempts = 0
			return
		}
	}
	t.attempts++
	if t.attempts > 5 {
		t.actions.Failed(fmt.Errorf("Windows 未能显示托盘图标，请从主窗口操作。"))
		postMessage.Call(hwnd, wmStop, 0, 0)
		return
	}
	t.retry = time.AfterFunc(time.Second, func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		if !t.stopped && t.wnd == hwnd {
			postMessage.Call(hwnd, wmRetry, 0, 0)
		}
	})
}

const wmTimer = 0x0113

func (t *Tray) cancelClick(hwnd uintptr) {
	if t.clickTimer != 0 {
		user.NewProc("KillTimer").Call(hwnd, t.clickTimer)
		t.clickTimer = 0
	}
	t.ignoreRelease = false
}

func (t *Tray) queueClick(hwnd uintptr) {
	if t.clickTimer != 0 {
		t.cancelClick(hwnd)
		t.actions.Open()
		return
	}
	interval, _, _ := user.NewProc("GetDoubleClickTime").Call()
	t.clickSequence++
	t.clickTimer, _, _ = user.NewProc("SetTimer").Call(hwnd, t.clickSequence, interval, 0)
	if t.clickTimer == 0 {
		t.actions.Open()
	}
}

func (t *Tray) proc(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case t.taskbarCreated:
		t.cancelClick(hwnd)
		t.attempts = 0
		t.publish(hwnd, nimAdd)
	case wmUpdate:
		t.publish(hwnd, nimModify)
	case wmRetry:
		t.publish(hwnd, nimAdd)
	case wmIcon:
		if wp != 1 || t.menuOpen {
			return 0
		}
		switch lp {
		case 0x201: // WM_LBUTTONDOWN
			t.ignoreRelease = false
		case 0x202: // WM_LBUTTONUP
			if t.ignoreRelease {
				t.ignoreRelease = false
			} else {
				t.queueClick(hwnd)
			}
		case 0x203: // WM_LBUTTONDBLCLK
			t.cancelClick(hwnd)
			t.ignoreRelease = true
			t.actions.Open()
		case 0x205: // WM_RBUTTONUP
			t.cancelClick(hwnd)
			t.showMenu(hwnd)
		}
	case wmTimer:
		if wp != 0 && wp == t.clickTimer {
			t.cancelClick(hwnd)
			t.actions.Toggle()
		}
	case wmStop:
		t.cancelClick(hwnd)
		if t.menuOpen {
			user.NewProc("EndMenu").Call()
		}
		user.NewProc("PostQuitMessage").Call(0)
	case 0x10: // WM_CLOSE: only the protected exit path may stop the app.
		return 0
	default:
		r, _, _ := defaultProc.Call(hwnd, msg, wp, lp)
		return r
	}
	return 0
}

func (t *Tray) popup(hwnd uintptr) {
	t.menuOpen = true
	defer func() { t.menuOpen = false }()
	menu, _, _ := user.NewProc("CreatePopupMenu").Call()
	if menu == 0 {
		t.actions.Open()
		return
	}
	defer user.NewProc("DestroyMenu").Call(menu)
	appendItem := user.NewProc("AppendMenuW")
	for i, label := range []string{"打开设置", "退出"} {
		if ok, _, _ := appendItem.Call(menu, 0, uintptr(i+1), uintptr(unsafe.Pointer(utf16(label)))); ok == 0 {
			t.actions.Open()
			return
		}
	}
	var pt point
	if ok, _, _ := user.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&pt))); ok == 0 {
		t.actions.Open()
		return
	}
	user.NewProc("SetForegroundWindow").Call(hwnd)
	const returnCmd, rightButton = 0x100, 0x2
	cmd, _, _ := user.NewProc("TrackPopupMenuEx").Call(menu, returnCmd|rightButton, uintptr(pt.x), uintptr(pt.y), hwnd, 0)
	postMessage.Call(hwnd, 0, 0, 0)
	switch cmd {
	case openSettings:
		t.actions.Open()
	case exitApp:
		t.actions.Exit()
	}
}
