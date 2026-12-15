package uiapp

import (
	"errors"
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"proxy_switch/internal/buildinfo"
	"proxy_switch/internal/core"
)

type Options struct {
	ConfigPath   string
	LicenseText  string
	NoticesText  string
	TitleIcon    *ui.SVG
	AppIcon      []byte
	ProxyOnIcon  []byte
	ProxyOffIcon []byte
}

type statusTray interface {
	Update(enabled bool, tip string)
}

type Model struct {
	backend       core.Backend
	options       Options
	context       *ui.Context
	window        *mygo.Window
	tray          statusTray
	windowIcon    int
	pendingToggle bool
	pendingExit   bool
	closing       bool

	address     *ui.Signal[string]
	port        *ui.Signal[float64]
	bypassText  *ui.Signal[string]
	bypassLocal *ui.Signal[bool]
	form        *ui.Memo[configForm]
	savedForm   *ui.Signal[configForm]
	dirty       *ui.Memo[bool]
	saveError   *ui.Signal[string]
	saving      bool
	cancelSave  func()

	state       *ui.Signal[core.ProxyState]
	hasStatus   *ui.Signal[bool]
	busy        *ui.Signal[bool]
	refreshing  *ui.Signal[bool]
	statusText  *ui.Signal[string]
	errorText   *ui.Signal[string]
	warningText *ui.Signal[string]
	aboutOpen   *ui.Signal[bool]
	exitOpen    *ui.Signal[bool]

	generation int
	exiting    bool
	closed     bool
	configErr  error
	sync       bool
}

func NewModel(backend core.Backend, options Options) *Model {
	config, err := core.LoadConfig(options.ConfigPath)
	initialError := ""
	if err != nil {
		config = core.DefaultConfig()
		initialError = loadErrorMessage(err)
	}
	m := &Model{
		backend: backend, options: options, configErr: err,
		address: ui.NewSignal(config.ProxyAddress), port: ui.NewSignal(float64(config.ProxyPort)),
		bypassText: ui.NewSignal(strings.Join(config.BypassAddresses, "\n")), bypassLocal: ui.NewSignal(config.BypassLocal),
		saveError: ui.NewSignal(initialError), state: ui.NewSignal(core.ProxyState{}), hasStatus: ui.NewSignal(false),
		busy: ui.NewSignal(false), refreshing: ui.NewSignal(false), statusText: ui.NewSignal("正在读取 Windows 代理状态…"),
		errorText: ui.NewSignal(""), warningText: ui.NewSignal(""),
		aboutOpen: ui.NewSignal(false), exitOpen: ui.NewSignal(false),
	}
	m.form = ui.NewMemo(func() configForm {
		return configForm{address: m.address.Get(), port: int(m.port.Get()), bypassText: m.bypassText.Get(),
			bypassLocal: m.bypassLocal.Get()}
	})
	m.savedForm = ui.NewSignal(m.form.Peek())
	m.dirty = ui.NewMemo(func() bool { return m.form.Get() != m.savedForm.Get() })
	return m
}

func (m *Model) SetWindow(window *mygo.Window) {
	m.window = window
	m.windowIcon = -1
	minimizeClicked, closeClicked := observeCaption(window.NativeHandle())
	window.OnClose(func(event *mygo.CloseEvent) {
		if m.exiting {
			return
		}
		event.PreventDefault()
		if closeClicked() && m.tray != nil {
			m.HideToTray()
		} else {
			window.Minimize()
		}
	})
	window.OnMinimize(func() {
		if minimizeClicked() {
			m.HideToTray()
		}
	})
	m.updateShell()
}

func (m *Model) SetTray(tray statusTray) {
	m.tray = tray
	m.updateShell()
}

func (m *Model) TrayFailed(err error) {
	if m.closed || m.exiting {
		return
	}
	m.tray = nil
	m.errorText.Set(err.Error())
	m.ShowWindow()
}

func (m *Model) HandleLaunch() {
	if m.window != nil {
		m.window.Update(m.ShowWindow)
	}
}

func (m *Model) updateShell() {
	known := m.hasStatus.Peek()
	enabled := known && m.state.Peek().Enabled
	kind, icon, tip := 1, m.options.ProxyOffIcon, "代理已关闭｜单击切换，双击打开设置"
	if enabled {
		kind, icon, tip = 2, m.options.ProxyOnIcon, "代理已开启｜单击切换，双击打开设置"
	}
	if !known {
		kind, icon, tip = 0, m.options.AppIcon, "状态未知｜请打开设置刷新"
	}
	if m.refreshing.Peek() {
		tip = "正在读取状态…"
	}
	if m.busy.Peek() {
		tip = "正在处理…"
	}
	if m.tray != nil {
		m.tray.Update(enabled, buildinfo.DisplayName+"｜"+tip)
	}
	if m.window != nil && m.windowIcon != kind && len(icon) > 0 {
		if m.window.SetIcon(icon) == nil {
			m.windowIcon = kind
		}
	}
}

func (m *Model) HideToTray() {
	if m.window != nil && !m.exiting && m.tray != nil {
		m.window.Hide()
	}
}

func (m *Model) ShowWindow() {
	if m.window == nil || m.exiting || m.closed {
		return
	}
	if m.window.IsMinimized() {
		m.window.Restore()
	}
	m.window.Show()
	m.window.Focus()
}

func (m *Model) post(fn func()) {
	if m.sync {
		fn()
		return
	}
	if m.window != nil {
		m.window.Update(fn)
	} else if m.context != nil {
		m.context.Post(fn)
	}
}

func (m *Model) run(work func()) {
	if m.sync {
		work()
	} else {
		go work()
	}
}

func (m *Model) beginOperation(message string) int {
	m.generation++
	m.refreshing.Set(false)
	m.busy.Set(true)
	m.errorText.Set("")
	m.warningText.Set("")
	m.statusText.Set(message)
	return m.generation
}

func (m *Model) currentGeneration(generation int) bool {
	return generation == m.generation && !m.closed && !m.exiting
}

func (m *Model) applyStatus(state core.ProxyState) {
	m.state.Set(state)
	m.hasStatus.Set(true)
}

type toggleResult struct {
	config     core.Config
	state      core.ProxyState
	pending    bool
	statusRead bool
	err        error
}

func (m *Model) finishOperation() {
	m.busy.Set(false)
	toggle, exit := m.pendingToggle, m.pendingExit
	m.pendingToggle, m.pendingExit = false, false
	if m.errorText.Peek() != "" || m.warningText.Peek() != "" {
		m.ShowWindow()
		return
	}
	if exit {
		m.RequestExit()
	} else if toggle {
		m.Toggle()
	}
}

func (m *Model) Toggle() {
	if m.closed || m.exiting || m.closing || m.pendingExit || m.exitOpen.Peek() {
		return
	}
	if m.busy.Peek() {
		m.pendingToggle = !m.pendingToggle
		return
	}
	m.switchProxy(true, false)
}

func (m *Model) ApplyButton() {
	if m.closed || m.exiting || m.busy.Peek() || m.refreshing.Peek() || !m.hasStatus.Peek() {
		return
	}
	m.switchProxy(false, !m.state.Peek().Enabled)
}

func (m *Model) switchProxy(fromTray, enable bool) {
	message := "正在切换 Windows 代理…"
	if !fromTray {
		message = "正在关闭 Windows 代理…"
		if enable {
			message = "正在开启 Windows 代理…"
		}
	}
	generation := m.beginOperation(message)
	form := m.form.Peek()
	loadFailed := m.configErr != nil && !m.dirty.Peek()
	m.run(func() {
		result := toggleResult{}
		if fromTray {
			state, err := m.backend.Status()
			result.err = err
			enable = !state.Enabled
		}
		if result.err == nil {
			switch {
			case !enable:
				result.err = m.backend.Disable()
			case loadFailed:
				result.err = errors.New("请先检查并修改代理配置。")
			default:
				result.config, result.err = form.normalized()
				if result.err == nil {
					result.err = m.backend.Enable(result.config)
				}
			}
		}
		result.readBack(m.backend, enable)
		m.post(func() {
			if !m.currentGeneration(generation) {
				return
			}
			defer m.finishOperation()
			m.showResult(result)
		})
	})
}

func (r *toggleResult) readBack(backend core.Backend, enable bool) {
	state, err := backend.Status()
	r.state, r.statusRead = state, err == nil
	if errors.Is(r.err, core.ErrNotificationPending) {
		r.err = nil
		r.pending = true
	}
	if err != nil {
		r.err = errors.Join(r.err, fmt.Errorf("无法回读 Windows 代理状态，请刷新：%w", err))
	} else if r.err == nil && state.Enabled != enable {
		if enable {
			r.err = errors.New("Windows 代理仍处于关闭状态，请检查系统策略或其他代理软件。")
		} else {
			r.err = errors.New("Windows 代理仍处于开启状态，请检查系统策略或其他代理软件。")
		}
	}
}

func (m *Model) showResult(r toggleResult) {
	if r.statusRead {
		m.applyStatus(r.state)
	} else {
		m.hasStatus.Set(false)
	}
	switch {
	case r.err != nil:
		m.errorText.Set(r.err.Error())
		m.statusText.Set("代理操作失败")
	case r.state.Enabled && (r.state.Server != r.config.ProxyServer() || r.state.Override != r.config.ProxyOverride()):
		m.warningText.Set("Windows 当前设置与本次应用的配置不一致，请检查系统策略或其他代理软件。")
		m.statusText.Set("代理已开启，请核对当前设置")
	case r.pending:
		m.statusText.Set(core.ErrNotificationPending.Error())
	case r.state.Enabled:
		m.statusText.Set("代理已开启")
	default:
		m.statusText.Set("代理已关闭，配置已保留")
	}
}

func (m *Model) RefreshStatus(manual bool) {
	if m.busy.Peek() || m.refreshing.Peek() || m.closed || m.exiting {
		return
	}
	m.generation++
	generation := m.generation
	m.refreshing.Set(true)
	if manual {
		m.errorText.Set("")
		m.warningText.Set("")
		m.statusText.Set("正在刷新 Windows 代理状态…")
	}
	m.run(func() {
		state, err := m.backend.Status()
		m.post(func() {
			if generation != m.generation || m.closed || m.exiting {
				return
			}
			m.refreshing.Set(false)
			if err != nil {
				m.hasStatus.Set(false)
				m.statusText.Set("无法读取代理状态")
				if manual {
					m.errorText.Set(err.Error())
				}
				return
			}
			m.applyStatus(state)
			if manual {
				m.statusText.Set("Windows 代理状态已刷新")
			} else if m.statusText.Peek() == "正在读取 Windows 代理状态…" || m.statusText.Peek() == "无法读取代理状态" {
				if state.Enabled {
					m.statusText.Set("代理已开启")
				} else {
					m.statusText.Set("代理已关闭，配置已保留")
				}
			}
		})
	})
}

func (m *Model) RequestExit() {
	if m.closed || m.exiting || m.closing {
		return
	}
	if m.busy.Peek() {
		m.pendingExit = true
		m.pendingToggle = false
		m.statusText.Set("当前操作完成后退出…")
		return
	}
	m.stopSaveTimer()
	if m.saving || (m.dirty.Peek() && m.saveError.Peek() == "") {
		m.pendingExit = true
		m.autoSave()
		return
	}
	if m.dirty.Peek() {
		m.ShowWindow()
		m.exitOpen.Set(true)
		return
	}
	m.startExit()
}

func (m *Model) startExit() {
	if m.busy.Peek() || m.exiting || m.closed || m.saving {
		return
	}
	m.exitOpen.Set(false)
	m.closing = true
	generation := m.beginOperation("正在关闭 Windows 代理并准备退出…")
	m.run(func() {
		var err error
		if backend, ok := m.backend.(interface{ DisableForExit() error }); ok {
			err = backend.DisableForExit()
		} else {
			err = m.backend.Disable()
		}
		state, readErr := m.backend.Status()
		err = errors.Join(err, readErr)
		if err == nil && state.Enabled {
			err = errors.New("Windows 代理仍处于开启状态，请检查系统策略或其他代理软件。")
		}
		m.post(func() {
			if !m.currentGeneration(generation) {
				return
			}
			if readErr == nil {
				m.applyStatus(state)
			} else {
				m.hasStatus.Set(false)
			}
			if err != nil {
				m.closing = false
				m.busy.Set(false)
				m.errorText.Set("退出未完成，请检查后重试。\n\n" + err.Error())
				m.statusText.Set("退出已取消")
				m.ShowWindow()
				return
			}
			m.exiting = true
			m.statusText.Set("代理已关闭，正在退出")
			mygo.App.Quit()
		})
	})
}

func (m *Model) Version() string { return buildinfo.Version }
