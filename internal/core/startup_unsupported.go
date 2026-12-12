//go:build !windows

package core

import "errors"

type StartupService struct{}

func NewStartupService() *StartupService { return &StartupService{} }

func AutoStartCommand(executablePath string) string {
	return `"` + executablePath + `" --autostart`
}

func (s *StartupService) SetAutoStart(executablePath string, enabled bool) error {
	if enabled {
		return errors.New("Windows 代理开关仅支持 Windows。")
	}
	return nil
}
