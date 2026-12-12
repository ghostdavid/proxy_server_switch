//go:build e2e

package main

import (
	"sync"

	"proxy_server_switch_go/internal/core"
)

type uiTestBackend struct {
	mu               sync.Mutex
	state            core.ProxyState
	autoStart        bool
	autoStartCommand string
}

func newUITestBackend() appBackend {
	return &uiTestBackend{state: core.ProxyState{
		Server:   "192.0.2.10:8080",
		Override: "localhost;127.*;192.168.*;*.example.com;<local>",
	}}
}

func (b *uiTestBackend) Status() (core.ProxyState, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.state, nil
}

func (b *uiTestBackend) Enable(config core.Config) error {
	normalized, err := core.NormalizeConfig(config)
	if err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.state = core.ProxyState{
		Enabled: true, Server: normalized.ProxyServer(), Override: normalized.ProxyOverride(),
	}
	return nil
}

func (b *uiTestBackend) Disable() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.state.Enabled = false
	return nil
}

func (b *uiTestBackend) SetAutoStart(executablePath string, enabled bool) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.autoStart = enabled
	b.autoStartCommand = core.AutoStartCommand(executablePath)
	return nil
}
