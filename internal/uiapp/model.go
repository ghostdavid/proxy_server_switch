package uiapp

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"proxy_server_switch_go/internal/buildinfo"
	"proxy_server_switch_go/internal/core"
)

type Options struct {
	ConfigPath     string
	ExecutablePath string
	Startup        core.StartupManager
	LicenseText    string
	NoticesText    string
	TitleIcon      *ui.SVG
	AppIcon        []byte
	ProxyOnIcon    []byte
	ProxyOffIcon   []byte
}

type Model struct {
	backend core.Backend
	options Options
	context *ui.Context
	window  *mygo.Window
	tray    *mygo.Tray

	address     *ui.Signal[string]
	port        *ui.Signal[float64]
	bypassText  *ui.Signal[string]
	bypassLocal *ui.Signal[bool]
	autoStart   *ui.Signal[bool]
	saved       core.Config
	savedRev    *ui.Signal[int]
	dirty       *ui.Memo[bool]

	state       *ui.Signal[core.ProxyState]
	hasStatus   *ui.Signal[bool]
	busy        *ui.Signal[bool]
	refreshing  *ui.Signal[bool]
	statusText  *ui.Signal[string]
	errorText   *ui.Signal[string]
	warningText *ui.Signal[string]
	aboutOpen   *ui.Signal[bool]
	exitOpen    *ui.Signal[bool]

	generation  int
	exiting     bool
	closed      bool
	configErr   error
	timerCancel func()
	sync        bool
}

func NewModel(backend core.Backend, options Options) *Model {
	config, err := core.LoadConfig(options.ConfigPath)
	initialError := ""
	if err != nil {
		config = core.DefaultConfig()
		initialError = err.Error() + "\n已载入默认配置，请检查后重新保存。"
	}
	m := &Model{
		backend: backend, options: options, saved: config, configErr: err,
		address: ui.NewSignal(config.ProxyAddress), port: ui.NewSignal(float64(config.ProxyPort)),
		bypassText: ui.NewSignal(strings.Join(config.BypassAddresses, "\n")), bypassLocal: ui.NewSignal(config.BypassLocal),
		autoStart: ui.NewSignal(config.AutoStart),
		savedRev:  ui.NewSignal(0), state: ui.NewSignal(core.ProxyState{}), hasStatus: ui.NewSignal(false),
		busy: ui.NewSignal(false), refreshing: ui.NewSignal(false), statusText: ui.NewSignal("正在读取 Windows 代理状态…"),
		errorText: ui.NewSignal(initialError), warningText: ui.NewSignal(""),
		aboutOpen: ui.NewSignal(false), exitOpen: ui.NewSignal(false),
	}
	m.dirty = ui.NewMemo(func() bool {
		m.savedRev.Get()
		return m.address.Get() != m.saved.ProxyAddress ||
			m.port.Get() != float64(m.saved.ProxyPort) ||
			m.bypassText.Get() != strings.Join(m.saved.BypassAddresses, "\n") ||
			m.bypassLocal.Get() != m.saved.BypassLocal ||
			m.autoStart.Get() != m.saved.AutoStart
	})
	return m
}

func (m *Model) SetWindow(window *mygo.Window) {
	m.window = window
	if len(m.options.AppIcon) > 0 {
		_ = window.SetIcon(m.options.AppIcon)
	}
	window.OnClose(func(event *mygo.CloseEvent) {
		if m.exiting {
			return
		}
		event.PreventDefault()
		m.HideToTray()
	})
	window.OnMinimize(m.HideToTray)
	m.updateShell(m.state.Peek())
}

func (m *Model) SetTray(tray *mygo.Tray) {
	m.tray = tray
	m.updateShell(m.state.Peek())
}

func (m *Model) updateShell(state core.ProxyState) {
	enabled := m.hasStatus.Peek() && state.Enabled
	icon := m.options.ProxyOffIcon
	tip := "代理已关闭｜单击切换"
	if enabled {
		icon = m.options.ProxyOnIcon
		tip = "代理已开启｜单击切换"
	}
	if !m.hasStatus.Peek() {
		tip = "Windows 代理开关｜状态读取中"
	}
	if m.tray != nil && len(icon) > 0 {
		_ = m.tray.SetIcon(icon, false)
		m.tray.SetToolTip(tip)
	}
	if m.window != nil && len(icon) > 0 {
		_ = m.window.SetIcon(icon)
	}
}

func (m *Model) HideToTray() {
	if m.window != nil && !m.exiting {
		m.window.Hide()
	}
}

func (m *Model) ShowWindow() {
	if m.window == nil || m.exiting {
		return
	}
	m.window.Show()
	m.window.Focus()
	m.RefreshStatus(false)
}

func (m *Model) post(fn func()) {
	if m.sync {
		fn()
		return
	}
	if m.context != nil {
		m.context.Post(fn)
	} else if m.window != nil {
		m.window.Update(fn)
	}
}

func (m *Model) run(work func()) {
	if m.sync {
		work()
	} else {
		go work()
	}
}

func (m *Model) draft() core.Config {
	text := strings.ReplaceAll(m.bypassText.Peek(), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return core.Config{
		ProxyAddress: m.address.Peek(), ProxyPort: int(m.port.Peek()),
		BypassAddresses: strings.Split(text, "\n"), BypassLocal: m.bypassLocal.Peek(),
		AutoStart: m.autoStart.Peek(),
	}
}

func (m *Model) validateDraft() (core.Config, bool) {
	config, err := core.NormalizeConfig(m.draft())
	if err != nil {
		m.errorText.Set(err.Error())
		m.statusText.Set("配置未通过校验")
		return core.Config{}, false
	}
	return config, true
}

func (m *Model) acceptConfig(config core.Config) {
	m.saved = config
	m.savedRev.Update(func(value int) int { return value + 1 })
	m.address.Set(config.ProxyAddress)
	m.port.Set(float64(config.ProxyPort))
	m.bypassText.Set(strings.Join(config.BypassAddresses, "\n"))
	m.bypassLocal.Set(config.BypassLocal)
	m.autoStart.Set(config.AutoStart)
	m.configErr = nil
}

func (m *Model) persistConfig(config, previous core.Config) (core.Config, error) {
	startupChanged := config.AutoStart != previous.AutoStart
	if startupChanged {
		if m.options.Startup == nil {
			return core.Config{}, fmt.Errorf("开机自启动设置不可用，配置未保存")
		}
		if err := m.options.Startup.SetAutoStart(m.options.ExecutablePath, config.AutoStart); err != nil {
			return core.Config{}, fmt.Errorf("无法更新开机自启动设置，配置未保存：%w", err)
		}
	}
	saved, err := core.SaveConfig(config, m.options.ConfigPath)
	if err == nil {
		return saved, nil
	}
	if startupChanged {
		if rollbackErr := m.options.Startup.SetAutoStart(m.options.ExecutablePath, previous.AutoStart); rollbackErr != nil {
			return core.Config{}, fmt.Errorf("%w\n恢复开机自启动设置失败：%v", err, rollbackErr)
		}
	}
	return core.Config{}, err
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

func (m *Model) Save() {
	if m.busy.Peek() {
		return
	}
	config, ok := m.validateDraft()
	if !ok {
		return
	}
	generation := m.beginOperation("正在保存配置…")
	previous := m.saved
	m.run(func() {
		saved, err := m.persistConfig(config, previous)
		m.post(func() {
			if !m.currentGeneration(generation) {
				return
			}
			m.busy.Set(false)
			if err != nil {
				m.errorText.Set(err.Error())
				m.statusText.Set("配置保存失败")
				return
			}
			m.acceptConfig(saved)
			m.statusText.Set("配置已保存")
		})
	})
}

type toggleResult struct {
	config     core.Config
	saved      bool
	state      core.ProxyState
	statusRead bool
	err        error
}

func (m *Model) Toggle() {
	if m.busy.Peek() || m.exiting {
		return
	}
	generation := m.beginOperation("正在读取并切换 Windows 代理…")
	draft := m.draft()
	previous := m.saved
	m.run(func() {
		result := toggleResult{}
		state, err := m.backend.Status()
		if err != nil {
			result.err = err
		} else if state.Enabled {
			m.post(func() {
				if m.currentGeneration(generation) {
					m.statusText.Set("正在关闭 Windows 代理…")
				}
			})
			err = m.backend.Disable()
			result.err = err
		} else {
			config, normalizeErr := core.NormalizeConfig(draft)
			if normalizeErr != nil {
				result.err = normalizeErr
			} else {
				m.post(func() {
					if m.currentGeneration(generation) {
						m.statusText.Set("正在保存配置并开启 Windows 代理…")
					}
				})
				result.config, result.err = m.persistConfig(config, previous)
				result.saved = result.err == nil
				if result.err == nil {
					result.err = m.backend.Enable(result.config)
				}
			}
		}
		if current, statusErr := m.backend.Status(); statusErr == nil {
			result.state, result.statusRead = current, true
		}
		m.post(func() {
			if !m.currentGeneration(generation) {
				return
			}
			m.busy.Set(false)
			if result.saved {
				m.acceptConfig(result.config)
			}
			if result.statusRead {
				m.applyStatus(result.state)
			} else {
				m.hasStatus.Set(false)
			}
			if result.err != nil {
				m.errorText.Set(result.err.Error())
				m.statusText.Set("代理操作失败")
				return
			}
			if result.state.Enabled {
				if !result.statusRead {
					m.errorText.Set("代理设置已写入，但无法回读 Windows 当前状态。")
					m.statusText.Set("请刷新代理状态")
					return
				}
				expectedServer := result.config.ProxyServer()
				expectedOverride := result.config.ProxyOverride()
				if result.state.Server != expectedServer || result.state.Override != expectedOverride {
					m.warningText.Set("设置已写入，但 Windows 当前状态与配置不一致。代理可能由组织策略或其他软件管理。")
					m.statusText.Set("代理已开启，请核对当前设置")
					return
				}
				m.statusText.Set("代理已开启")
				return
			}
			if result.statusRead {
				m.statusText.Set("代理已关闭，配置已保留")
			} else {
				m.statusText.Set("操作完成，但无法回读代理状态")
			}
		})
	})
}

func (m *Model) EnableAtStartup() {
	if m.busy.Peek() || m.exiting {
		return
	}
	if m.configErr != nil {
		m.errorText.Set("无法使用已保存配置自动开启代理。\n\n" + m.configErr.Error())
		m.statusText.Set("自动开启代理失败")
		m.ShowWindow()
		return
	}
	config := m.saved
	if !config.AutoStart {
		return
	}
	generation := m.beginOperation("正在按已保存配置自动开启 Windows 代理…")
	m.run(func() {
		result := toggleResult{config: config}
		result.err = m.backend.Enable(config)
		if current, statusErr := m.backend.Status(); statusErr == nil {
			result.state, result.statusRead = current, true
		} else if result.err == nil {
			result.err = fmt.Errorf("代理设置已写入，但无法回读 Windows 当前状态：%w", statusErr)
		}
		if result.err == nil && result.statusRead && !result.state.Enabled {
			result.err = fmt.Errorf("Windows 代理仍处于关闭状态，可能被组织策略或其他软件修改")
		}
		m.post(func() {
			if !m.currentGeneration(generation) {
				return
			}
			m.busy.Set(false)
			if result.statusRead {
				m.applyStatus(result.state)
			} else {
				m.hasStatus.Set(false)
			}
			if result.err != nil {
				m.errorText.Set("开机自动开启代理失败。\n\n" + result.err.Error())
				m.statusText.Set("自动开启代理失败")
				m.ShowWindow()
				return
			}
			if result.state.Server != config.ProxyServer() || result.state.Override != config.ProxyOverride() {
				m.warningText.Set("代理已开启，但 Windows 当前状态与保存的配置不一致。代理可能由组织策略或其他软件管理。")
				m.statusText.Set("代理已自动开启，请核对当前设置")
				m.ShowWindow()
				return
			}
			m.statusText.Set("代理已按保存配置自动开启")
		})
	})
}

func (m *Model) RefreshStatus(manual bool) {
	if m.busy.Peek() || m.refreshing.Peek() || m.closed || m.exiting {
		return
	}
	m.generation++
	generation := m.generation
	m.refreshing.Set(true)
	if manual {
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

func (m *Model) scheduleStatusRefresh() {
	if m.closed {
		return
	}
	m.timerCancel = m.context.After(2*time.Second, func() {
		m.RefreshStatus(false)
		m.scheduleStatusRefresh()
	})
}

func (m *Model) RequestExit() {
	if m.busy.Peek() || m.exiting {
		return
	}
	if m.dirty.Peek() {
		m.ShowWindow()
		m.exitOpen.Set(true)
		return
	}
	m.startExit(false, core.Config{})
}

func (m *Model) ConfirmExit(save bool) {
	m.exitOpen.Set(false)
	if m.busy.Peek() || m.exiting {
		return
	}
	var config core.Config
	if save {
		var ok bool
		config, ok = m.validateDraft()
		if !ok {
			return
		}
	}
	m.startExit(save, config)
}

func (m *Model) startExit(save bool, config core.Config) {
	generation := m.beginOperation("正在关闭 Windows 代理并准备退出…")
	previous := m.saved
	m.run(func() {
		var saved core.Config
		var err error
		if save {
			saved, err = m.persistConfig(config, previous)
		}
		if err == nil {
			err = m.backend.Disable()
		}
		var state core.ProxyState
		statusRead := false
		if err == nil {
			state, err = m.backend.Status()
			statusRead = err == nil
			if err == nil && state.Enabled {
				err = fmt.Errorf("Windows 代理仍处于开启状态，可能被组织策略或其他软件重新开启")
			}
		}
		m.post(func() {
			if generation != m.generation || m.closed || m.exiting {
				return
			}
			if save && saved.ProxyAddress != "" {
				m.acceptConfig(saved)
			}
			if statusRead {
				m.applyStatus(state)
			}
			if err != nil {
				m.busy.Set(false)
				m.errorText.Set("关闭代理失败，软件尚未退出。\n\n" + err.Error())
				m.statusText.Set("退出已取消")
				m.ShowWindow()
				return
			}
			m.exiting = true
			m.statusText.Set("代理已关闭，正在退出")
			if m.tray != nil {
				m.tray.Destroy()
			}
			mygo.App.Quit()
		})
	})
}

func (m *Model) Version() string { return buildinfo.Version }
