package main

import (
	_ "embed"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"proxy_server_switch_go/internal/buildinfo"
	"proxy_server_switch_go/internal/core"
	"proxy_server_switch_go/internal/uiapp"
)

//go:embed LICENSE
var licenseText string

//go:embed THIRD_PARTY_NOTICES.md
var noticesText string

//go:embed resources/app-icon.svg
var appIconSVG []byte

//go:embed resources/app-icon.png
var appIcon []byte

//go:embed resources/proxy-on.png
var proxyOnIcon []byte

//go:embed resources/proxy-off.png
var proxyOffIcon []byte

//go:embed resources/proxy-on-tray.png
var proxyOnTrayIcon []byte

//go:embed resources/proxy-off-tray.png
var proxyOffTrayIcon []byte

type appBackend interface {
	core.Backend
	core.StartupManager
}

func autoStartRequested(args []string) bool {
	for _, arg := range args {
		if arg == "--autostart" {
			return true
		}
	}
	return false
}

func main() {
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	executable, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	titleIcon, err := ui.ParseSVG(appIconSVG)
	if err != nil {
		log.Printf("解析标题栏图标失败: %v", err)
	}
	var backend core.Backend = core.NewService()
	var startup core.StartupManager = core.NewStartupService()
	if automationBuild && os.Getenv("PROXY_SWITCH_UI_TEST") == "1" {
		testBackend := newUITestBackend()
		backend = testBackend
		startup = testBackend
	}
	autoStart := autoStartRequested(os.Args[1:])
	model := uiapp.NewModel(backend, uiapp.Options{
		ConfigPath: filepath.Join(filepath.Dir(executable), "config.json"), ExecutablePath: executable, Startup: startup,
		LicenseText: licenseText, NoticesText: noticesText, TitleIcon: titleIcon,
		AppIcon: appIcon, ProxyOnIcon: proxyOnIcon, ProxyOffIcon: proxyOffIcon,
		ProxyOnTrayIcon: proxyOnTrayIcon, ProxyOffTrayIcon: proxyOffTrayIcon,
	})
	mygo.App.OnSecondInstance(func(args []string, _ string) {
		if autoStartRequested(args) {
			model.EnableAtStartup()
			return
		}
		model.ShowWindow()
	})
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.WhenReady(func() {
		window := mygo.NewWindow(mygo.WindowOptions{
			Title: fmt.Sprintf("Windows 代理开关 v%s", buildinfo.Version),
			Width: 760, Height: 720, MinWidth: 680, MinHeight: 640,
			TitleBarStyle: mygo.TitleBarHidden, TitleBarHeight: 44, Hidden: autoStart,
			Content: ui.View(model.View),
		})
		model.SetWindow(window)
		menu := mygo.NewMenu([]*mygo.MenuItem{
			{Label: "打开设置", Click: func(*mygo.MenuItem, *mygo.Window) { model.ShowWindow() }},
			{Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) { model.RequestExit() }},
		})
		tray, err := mygo.NewTray(mygo.TrayOptions{
			ID: "proxy-switch", Icon: proxyOffTrayIcon, ToolTip: "Windows 代理开关", Menu: menu,
		})
		if err != nil {
			log.Printf("创建托盘图标失败: %v", err)
			model.ShowWindow()
			return
		}
		tray.OnClick(model.Toggle)
		model.SetTray(tray)
		if autoStart {
			model.EnableAtStartup()
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
