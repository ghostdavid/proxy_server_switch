package main

import (
	_ "embed"
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"proxy_switch/internal/buildinfo"
	"proxy_switch/internal/core"
	"proxy_switch/internal/tray"
	"proxy_switch/internal/uiapp"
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

func main() {
	name := buildinfo.Name
	if automationBuild {
		if os.Getenv("PROXY_SWITCH_UI_TEST") != "1" {
			log.Fatal("UI test build requires PROXY_SWITCH_UI_TEST=1")
		}
		name += "-e2e"
	}
	mygo.App.SetName(name)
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
	if automationBuild {
		backend = newUITestBackend()
	}
	model := uiapp.NewModel(backend, uiapp.Options{
		ConfigPath:  filepath.Join(filepath.Dir(executable), "config.json"),
		LicenseText: licenseText, NoticesText: noticesText, TitleIcon: titleIcon,
		AppIcon: appIcon, ProxyOnIcon: proxyOnIcon, ProxyOffIcon: proxyOffIcon,
	})
	mygo.App.OnSecondInstance(func([]string, string) {
		model.HandleLaunch()
	})
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.WhenReady(func() {
		window := mygo.NewWindow(mygo.WindowOptions{
			Title: buildinfo.DisplayName,
			Width: 760, Height: 720, MinWidth: 680, MinHeight: 640,
			TitleBarStyle: mygo.TitleBarHidden, TitleBarHeight: 44,
			Content: ui.View(model.View),
		})
		model.SetWindow(window)
		icon := tray.New(proxyOnTrayIcon, proxyOffTrayIcon, buildinfo.DisplayName, tray.Actions{
			Open:   func() { window.Update(model.ShowWindow) },
			Toggle: func() { window.Update(model.Toggle) },
			Exit:   func() { window.Update(model.RequestExit) },
			Failed: func(err error) { window.Update(func() { model.TrayFailed(err) }) },
		})
		mygo.App.OnQuit(icon.Close)
		model.SetTray(icon)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
