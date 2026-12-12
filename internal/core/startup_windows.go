//go:build windows

package core

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows/registry"
)

const (
	runKeyPath   = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValueName = "WindowsProxySwitch"
	autoStartArg = "--autostart"
)

type StartupService struct{}

func NewStartupService() *StartupService { return &StartupService{} }

func AutoStartCommand(executablePath string) string {
	return `"` + executablePath + `" ` + autoStartArg
}

func (s *StartupService) SetAutoStart(executablePath string, enabled bool) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("无法访问 Windows 开机启动项：%w", err)
	}
	defer key.Close()
	if enabled {
		if executablePath == "" {
			return errors.New("无法确定程序路径，不能启用开机自启动。")
		}
		if err := key.SetStringValue(runValueName, AutoStartCommand(executablePath)); err != nil {
			return fmt.Errorf("无法启用开机自启动：%w", err)
		}
		return nil
	}
	if err := key.DeleteValue(runValueName); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("无法关闭开机自启动：%w", err)
	}
	return nil
}
