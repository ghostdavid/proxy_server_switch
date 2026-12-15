package uiapp

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"proxy_switch/internal/buildinfo"
)

var (
	pageStyle    = s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(18, 22), s.Gap(12))
	cardStyle    = s.Of(s.Width(s.Fill), s.Padding(14, 16), s.Gap(10), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(10))
	sectionTitle = s.Of(s.FontSize(17), s.FontWeight(s.Semibold))
	mutedText    = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	fieldLabel   = s.Of(s.Width(112), s.NoShrink(true), s.FontSize(13))
	fillInput    = s.Of(s.Width(s.Fill), s.Grow(1), s.MinWidth(0))
)

func (m *Model) View() {
	m.context = ui.Current()
	m.watchConfig()
	ui.OnCleanup(func() {
		m.stopSaveTimer()
		m.closed = true
		m.generation++
	})
	m.context.Post(func() { m.RefreshStatus(false) })
	ui.Effect(func() {
		m.state.Get()
		m.hasStatus.Get()
		m.busy.Get()
		m.refreshing.Get()
		m.updateShell()
	})

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		m.titleBar()
		ui.Column().Style(pageStyle).Children(func() {
			m.statusCard()
			m.configCard()
			m.notice(m.saveError, "config-error", s.Palette.Danger)
			m.notice(m.errorText, "error", s.Palette.Danger)
			m.notice(m.warningText, "warning", s.Palette.Warning)
			m.footer()
		})
	})
	m.aboutDialog()
	m.exitDialog()
}

func (m *Model) titleBar() {
	bar := ui.Current().TitleBar()
	ui.Row().DragWindow().Label("应用标题栏").Key("app-titlebar").Style(s.Dynamic(func() s.Attr {
		bounds := bar.Get()
		return s.Of(
			s.Width(s.Fill), s.Height(max(44, bounds.Height)), s.NoShrink(true),
			s.Padding(0, bounds.Right, 0, max(12, bounds.Left)), s.Gap(9), s.Align(s.Center),
			s.Background(s.Palette.Surface),
		)
	})).Children(func() {
		if m.options.TitleIcon != nil {
			ui.Image(m.options.TitleIcon).Fit(ui.Contain).Style(s.Width(24), s.Height(24), s.NoShrink(true))
		}
		ui.Text(buildinfo.DisplayName).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true))
	})
}

func (m *Model) statusCard() {
	ui.Column().Style(cardStyle).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Text(func() string {
				if !m.hasStatus.Get() {
					if m.refreshing.Get() || m.busy.Get() {
						return "● 正在读取代理状态"
					}
					return "● 无法读取代理状态"
				}
				if m.state.Get().Enabled {
					return "● 代理已开启"
				}
				return "● 代理已关闭"
			}).Style(s.Dynamic(func() s.Attr {
				color := s.Palette.TextMuted
				if !m.hasStatus.Get() {
					if !m.refreshing.Get() && !m.busy.Get() {
						color = s.Palette.Danger
					}
				} else if m.state.Get().Enabled {
					color = s.Palette.Success
				}
				return s.Of(s.FontSize(17), s.FontWeight(s.Semibold), s.TextColor(color), s.Grow(1))
			})).Key("proxy-status")
			ui.Show(m.refreshing.Get, func() { ui.Spinner().Label("正在刷新状态") })
			ui.Button("刷新状态").Key("refresh-status").Disabled(func() bool {
				return m.busy.Get() || m.refreshing.Get()
			}).OnClick(func() { m.RefreshStatus(true) })
		})
		ui.Text(func() string {
			if !m.hasStatus.Get() {
				return "当前 Windows 代理地址：读取失败或尚未取得状态"
			}
			server := m.state.Get().Server
			if server == "" {
				return "当前 Windows 代理地址：未设置"
			}
			return "当前 Windows 代理地址：" + server
		}).Style(mutedText, s.SingleLine(true)).Key("current-proxy")
	})
}

func (m *Model) configCard() {
	ui.Column().Disabled(m.busy.Get).DimDisabled(false).Style(cardStyle, s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Text("代理配置").Style(sectionTitle)
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Text("代理 IP 地址").Style(fieldLabel)
			ui.TextInput(m.address).Label("代理 IP 地址").Key("proxy-address").Style(fillInput)
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Text("端口").Style(fieldLabel)
			ui.NumberInput(m.port, 1, 65535, 1).Label("代理端口").Key("proxy-port")
			ui.Text("范围 1–65535").Style(mutedText)
		})
		ui.Checkbox(m.bypassLocal, "请勿将代理服务器用于本地（Intranet）地址").Key("bypass-local")
		ui.Text("请勿对以下列条目开头的地址使用代理服务器").Style(s.FontSize(13))
		ui.TextArea(m.bypassText).Label("例外地址，每行一个条目").Key("bypass-addresses").Style(fillInput, s.Height(150), s.MinHeight(90), s.Grow(1))
		ui.Text("每行一个条目，例如 192.168.* 或 *.example.com").Style(mutedText)
		m.actionRow()
	})
}

type buttonState struct {
	label            string
	danger, disabled bool
}

func (m *Model) actionRow() {
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Show(m.busy.Get, func() { ui.Spinner().Label("正在执行代理操作") })
			ui.Text(func() string {
				if m.saveError.Get() != "" {
					return "配置未保存"
				}
				if m.dirty.Get() {
					return "正在自动保存…"
				}
				return "配置更改会自动保存"
			}).Style(s.Dynamic(func() s.Attr {
				color := s.Palette.Success
				if m.dirty.Get() || m.saveError.Get() != "" {
					color = s.Palette.Warning
				}
				return s.Of(mutedText, s.TextColor(color), s.SingleLine(true))
			})).Key("dirty-status")
		})
		action := ui.NewMemo(func() buttonState {
			switch {
			case m.busy.Get():
				return buttonState{label: "处理中…", disabled: true}
			case m.refreshing.Get():
				return buttonState{label: "读取中…", disabled: true}
			case !m.hasStatus.Get():
				return buttonState{label: "请刷新状态", disabled: true}
			case m.state.Get().Enabled:
				return buttonState{label: "关闭代理", danger: true}
			default:
				return buttonState{label: "开启代理"}
			}
		})
		ui.Button(func() string { return action.Get().label }).Key("toggle-proxy").Disabled(func() bool { return action.Get().disabled }).Style(
			s.Width(154), s.BorderWidth(0), s.Dynamic(func() s.Attr {
				state := action.Get()
				bg, hover, pressed, text := s.Palette.Accent, s.Palette.AccentHover, s.Palette.AccentPressed, s.Palette.AccentText
				if state.disabled {
					bg, hover, pressed, text = s.Palette.SurfacePressed, s.Palette.SurfacePressed, s.Palette.SurfacePressed, s.Palette.Text
				} else if state.danger {
					bg, hover, pressed, text = s.Hex("#b42318"), s.Hex("#a11c12"), s.Hex("#86180f"), s.Hex("#fff")
				}
				return s.Of(s.Background(bg), s.TextColor(text), s.Hover(s.Background(hover)), s.Pressed(s.Background(pressed)))
			})).OnClick(m.ApplyButton)
	})
}

func (m *Model) notice(text *ui.Signal[string], key string, color s.Color) {
	ui.Show(func() bool { return text.Get() != "" }, func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(10), s.Background(color.Alpha(0.1)), s.Radius(8)).Children(func() {
			ui.Text(text).Style(s.FontSize(12), s.TextColor(color), s.Grow(1), s.MinWidth(0)).Key(key + "-message")
			if text != m.saveError {
				ui.Button("关闭").Key("dismiss-" + key).OnClick(func() { text.Set("") })
			}
		})
	})
}

func (m *Model) footer() {
	ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.Text(m.statusText).Style(mutedText, s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Key("status-message")
		ui.Button("关于").Key("about").OnClick(func() { m.aboutOpen.Set(true) })
		ui.Button("退出").Key("exit-app").OnClick(m.RequestExit)
	})
	ui.Text("仅管理当前用户的手动系统代理，无需管理员权限；不检测代理服务器可用性。").Style(mutedText)
}

func (m *Model) aboutDialog() {
	ui.Dialog(m.aboutOpen, func(panel ui.Element) {
		panel.Label("关于 "+buildinfo.DisplayName).Key("about-dialog").Style(s.Width(650), s.Padding(22), s.Gap(10))
		ui.Text(buildinfo.DisplayName+" v"+m.Version()).Style(s.FontSize(20), s.FontWeight(s.Bold))
		ui.Text(buildinfo.Name + " · Go + MyGo 原生界面\n项目许可证：CC BY-NC-SA 4.0").Style(mutedText)
		ui.ScrollView().Style(s.Height(350)).Children(func() {
			ui.Text(m.options.LicenseText + "\n\n" + m.options.NoticesText).Style(s.FontSize(11))
		})
		ui.PrimaryButton("关闭").Key("close-about").OnClick(func() { m.aboutOpen.Set(false) })
	})
}

func (m *Model) exitDialog() {
	ui.Dialog(m.exitOpen, func(panel ui.Element) {
		panel.Label("退出"+buildinfo.DisplayName).Key("exit-dialog").Style(s.Width(520), s.Padding(22), s.Gap(12))
		ui.Text("配置未能自动保存").Style(s.FontSize(20), s.FontWeight(s.Bold))
		ui.Text(m.saveError).Style(s.FontSize(13))
		ui.Text("放弃本次修改并退出？退出前会关闭 Windows 系统代理。").Style(s.FontSize(13))
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button("取消").Key("cancel-exit").OnClick(func() { m.exitOpen.Set(false) })
			ui.Button("放弃修改并退出").Key("exit-without-save").OnClick(m.startExit)
		})
	})
}
