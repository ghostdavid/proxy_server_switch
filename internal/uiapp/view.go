package uiapp

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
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
	ui.OnCleanup(func() {
		m.closed = true
		m.generation++
		if m.timerCancel != nil {
			m.timerCancel()
		}
	})
	m.context.Post(func() { m.RefreshStatus(false) })
	m.scheduleStatusRefresh()
	ui.Effect(func() {
		state := m.state.Get()
		m.hasStatus.Get()
		m.updateShell(state)
	})

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		m.titleBar()
		ui.Column().Style(pageStyle).Children(func() {
			m.statusCard()
			m.configCard()
			m.notice(m.errorText, true)
			m.notice(m.warningText, false)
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
		ui.Text("Windows 代理开关").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true))
	})
}

func (m *Model) statusCard() {
	ui.Column().Style(cardStyle).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Text(func() string {
				if !m.hasStatus.Get() {
					return "● 无法读取代理状态"
				}
				if m.state.Get().Enabled {
					return "● 代理已开启"
				}
				return "● 代理已关闭"
			}).Style(s.Dynamic(func() s.Attr {
				color := s.Palette.TextMuted
				if !m.hasStatus.Get() {
					color = s.Palette.Danger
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
	ui.Column().Style(cardStyle, s.Grow(1), s.MinHeight(0)).Children(func() {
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
		ui.Checkbox(m.autoStart, "开机自启动").Key("auto-start")
		ui.Text("登录 Windows 后自动在托盘运行，并使用已保存的配置开启代理。").Style(mutedText)
		ui.Text("请勿对以下列条目开头的地址使用代理服务器").Style(s.FontSize(13))
		ui.TextArea(m.bypassText).Label("例外地址，每行一个条目").Key("bypass-addresses").Style(fillInput, s.Height(150), s.MinHeight(90), s.Grow(1))
		ui.Text("每行一个条目，例如 192.168.* 或 *.example.com").Style(mutedText)
		m.actionRow()
	})
}

func (m *Model) actionRow() {
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Button("保存配置").Key("save-config").Disabled(func() bool {
			return m.busy.Get() || !m.dirty.Get()
		}).OnClick(m.Save)
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Show(m.busy.Get, func() { ui.Spinner().Label("正在执行代理操作") })
			ui.Text(func() string {
				if m.busy.Get() {
					return "正在执行…"
				}
				if m.dirty.Get() {
					return "配置尚未保存"
				}
				return "配置已保存"
			}).Style(s.Dynamic(func() s.Attr {
				color := s.Palette.Success
				if m.dirty.Get() {
					color = s.Palette.Warning
				}
				return s.Of(mutedText, s.TextColor(color), s.SingleLine(true))
			})).Key("dirty-status")
		})
		ui.PrimaryButton(func() string {
			if m.hasStatus.Get() && m.state.Get().Enabled {
				return "关闭代理"
			}
			return "保存并开启代理"
		}).Key("toggle-proxy").Disabled(m.busy.Get).Style(s.Dynamic(func() s.Attr {
			if m.hasStatus.Get() && m.state.Get().Enabled {
				return s.Of(s.Background(s.Palette.Danger), s.Hover(s.Background(s.Palette.Danger)))
			}
			return s.Attr{}
		})).OnClick(m.Toggle)
	})
}

func (m *Model) notice(text *ui.Signal[string], isError bool) {
	ui.Show(func() bool { return text.Get() != "" }, func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(10), s.Background(s.Palette.Warning.Alpha(0.1)), s.Radius(8)).Children(func() {
			ui.Text(text).Style(s.Dynamic(func() s.Attr {
				color := s.Palette.Warning
				if isError {
					color = s.Palette.Danger
				}
				return s.Of(s.FontSize(12), s.TextColor(color), s.Grow(1), s.MinWidth(0))
			})).Key(map[bool]string{true: "error-message", false: "warning-message"}[isError])
			ui.Button("关闭").Key(map[bool]string{true: "dismiss-error", false: "dismiss-warning"}[isError]).OnClick(func() { text.Set("") })
		})
	})
}

func (m *Model) footer() {
	ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.Text(m.statusText).Style(mutedText, s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Key("status-message")
		ui.Button("关于").Key("about").OnClick(func() { m.aboutOpen.Set(true) })
		ui.Button("退出").Key("exit-app").OnClick(m.RequestExit)
		ui.Text("v"+m.Version()).Style(mutedText, s.NoShrink(true))
	})
	ui.Text("仅管理当前用户的手动系统代理，无需管理员权限；不检测代理服务器可用性。").Style(mutedText)
}

func (m *Model) aboutDialog() {
	ui.Dialog(m.aboutOpen, func(panel ui.Element) {
		panel.Label("关于 Windows 代理开关").Key("about-dialog").Style(s.Width(650), s.Padding(22), s.Gap(10))
		ui.Text("Windows 代理开关 v"+m.Version()).Style(s.FontSize(20), s.FontWeight(s.Bold))
		ui.Text("Go + MyGo 原生界面\n项目许可证：CC BY-NC-SA 4.0").Style(mutedText)
		ui.ScrollView().Style(s.Height(350)).Children(func() {
			ui.Text(m.options.LicenseText + "\n\n" + m.options.NoticesText).Style(s.FontSize(11))
		})
		ui.PrimaryButton("关闭").Key("close-about").OnClick(func() { m.aboutOpen.Set(false) })
	})
}

func (m *Model) exitDialog() {
	ui.Dialog(m.exitOpen, func(panel ui.Element) {
		panel.Label("退出代理开关").Key("exit-dialog").Style(s.Width(520), s.Padding(22), s.Gap(12))
		ui.Text("配置尚未保存，是否保存后退出？").Style(s.FontSize(20), s.FontWeight(s.Bold))
		ui.Text("退出前会关闭 Windows 系统代理。选择“不保存退出”将放弃本次未保存的配置修改，但保留此前已保存的文件。").Style(s.FontSize(13))
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button("取消").Key("cancel-exit").OnClick(func() { m.exitOpen.Set(false) })
			ui.Button("不保存退出").Key("exit-without-save").OnClick(func() { m.ConfirmExit(false) })
			ui.PrimaryButton("保存并退出").Key("exit-with-save").OnClick(func() { m.ConfirmExit(true) })
		})
	})
}
