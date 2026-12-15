//go:build windows

package core

import (
	"errors"
	"fmt"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const internetSettingsKey = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

type Service struct{ notifications *notifier }

type valueSnapshot struct {
	server         string
	serverExists   bool
	override       string
	overrideExists bool
	enabled        uint32
	enabledExists  bool
}

func NewService() *Service { return &Service{notifications: &notifier{send: notifyProxySettings}} }

func openSettings(access uint32) (registry.Key, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, internetSettingsKey, access)
	if err != nil {
		return 0, fmt.Errorf("无法访问 Windows 代理设置：%w", err)
	}
	return key, nil
}

func readString(key registry.Key, name string) (string, bool, error) {
	value, _, err := key.GetStringValue(name)
	if errors.Is(err, registry.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("读取 %s 失败：%w", name, err)
	}
	return value, true, nil
}

func readEnabled(key registry.Key) (bool, bool, error) {
	value, _, err := key.GetIntegerValue("ProxyEnable")
	if errors.Is(err, registry.ErrNotExist) {
		return false, false, nil
	}
	if err != nil {
		return false, false, fmt.Errorf("读取 ProxyEnable 失败：%w", err)
	}
	return value != 0, true, nil
}

func (s *Service) Status() (ProxyState, error) {
	key, err := openSettings(registry.QUERY_VALUE)
	if err != nil {
		return ProxyState{}, err
	}
	defer key.Close()
	server, _, err := readString(key, "ProxyServer")
	if err != nil {
		return ProxyState{}, err
	}
	override, _, err := readString(key, "ProxyOverride")
	if err != nil {
		return ProxyState{}, err
	}
	enabled, _, err := readEnabled(key)
	if err != nil {
		return ProxyState{}, err
	}
	return ProxyState{Enabled: enabled, Server: server, Override: override}, nil
}

func takeSnapshot(key registry.Key) (valueSnapshot, error) {
	var snapshot valueSnapshot
	server, serverExists, err := readString(key, "ProxyServer")
	if err != nil {
		return snapshot, err
	}
	override, overrideExists, err := readString(key, "ProxyOverride")
	if err != nil {
		return snapshot, err
	}
	enabled, enabledExists, err := readEnabled(key)
	if err != nil {
		return snapshot, err
	}
	snapshot.server, snapshot.serverExists = server, serverExists
	snapshot.override, snapshot.overrideExists = override, overrideExists
	snapshot.enabled, snapshot.enabledExists = boolToDWord(enabled), enabledExists
	return snapshot, nil
}

func boolToDWord(value bool) uint32 {
	if value {
		return 1
	}
	return 0
}

func restoreValue(key registry.Key, name string, exists bool, restore func() error) error {
	if exists {
		return restore()
	}
	err := key.DeleteValue(name)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}

func restoreSnapshot(key registry.Key, snapshot valueSnapshot) error {
	var errs []error
	if err := restoreValue(key, "ProxyServer", snapshot.serverExists, func() error {
		return key.SetStringValue("ProxyServer", snapshot.server)
	}); err != nil {
		errs = append(errs, fmt.Errorf("恢复 ProxyServer：%w", err))
	}
	if err := restoreValue(key, "ProxyOverride", snapshot.overrideExists, func() error {
		return key.SetStringValue("ProxyOverride", snapshot.override)
	}); err != nil {
		errs = append(errs, fmt.Errorf("恢复 ProxyOverride：%w", err))
	}
	if err := restoreValue(key, "ProxyEnable", snapshot.enabledExists, func() error {
		return key.SetDWordValue("ProxyEnable", snapshot.enabled)
	}); err != nil {
		errs = append(errs, fmt.Errorf("恢复 ProxyEnable：%w", err))
	}
	return errors.Join(errs...)
}

func (s *Service) Enable(config Config) error {
	normalized, err := NormalizeConfig(config)
	if err != nil {
		return err
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, internetSettingsKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("无法开启 Windows 代理：%w", err)
	}
	defer key.Close()
	snapshot, err := takeSnapshot(key)
	if err != nil {
		return fmt.Errorf("无法读取原代理设置：%w", err)
	}

	writeErr := key.SetStringValue("ProxyServer", normalized.ProxyServer())
	if writeErr == nil {
		writeErr = key.SetStringValue("ProxyOverride", normalized.ProxyOverride())
	}
	if writeErr == nil {
		writeErr = key.SetDWordValue("ProxyEnable", 1)
	}
	if writeErr != nil {
		if rollbackErr := restoreSnapshot(key, snapshot); rollbackErr != nil {
			return fmt.Errorf("无法开启 Windows 代理：%w\n恢复原代理设置失败：%v", writeErr, rollbackErr)
		}
		return fmt.Errorf("无法开启 Windows 代理，已恢复原设置：%w", writeErr)
	}
	return s.notifications.request().wait(notificationWait)
}

func (s *Service) Disable() error {
	return s.disable(notificationWait)
}

func (s *Service) DisableForExit() error {
	return s.disable(3 * time.Second)
}

func (s *Service) disable(wait time.Duration) error {
	key, err := openSettings(registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("无法关闭 Windows 代理：%w", err)
	}
	defer key.Close()
	if err := key.SetDWordValue("ProxyEnable", 0); err != nil {
		return fmt.Errorf("无法关闭 Windows 代理：%w", err)
	}
	return s.notifications.request().wait(wait)
}

var internetSetOption = windows.NewLazySystemDLL("wininet.dll").NewProc("InternetSetOptionW")

func notifyProxySettings() error {
	if err := internetSetOption.Find(); err != nil {
		return fmt.Errorf("代理设置已写入，但无法载入 WinINet：%w", err)
	}
	for _, option := range []uintptr{39, 37} {
		result, _, callErr := internetSetOption.Call(0, option, 0, 0)
		if result == 0 {
			return fmt.Errorf("代理设置已写入，但刷新通知失败（%d）：%w", option, callErr)
		}
	}
	return nil
}
