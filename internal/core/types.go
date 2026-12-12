package core

import "fmt"

type Config struct {
	ProxyAddress    string   `json:"ProxyAddress"`
	ProxyPort       int      `json:"ProxyPort"`
	BypassAddresses []string `json:"BypassAddresses"`
	BypassLocal     bool     `json:"BypassLocal"`
	AutoStart       bool     `json:"AutoStart"`
}

type ProxyState struct {
	Enabled  bool
	Server   string
	Override string
}

type Backend interface {
	Status() (ProxyState, error)
	Enable(Config) error
	Disable() error
}

type StartupManager interface {
	SetAutoStart(executablePath string, enabled bool) error
}

func DefaultConfig() Config {
	return Config{ProxyAddress: "127.0.0.1", ProxyPort: 7890, BypassAddresses: []string{}, BypassLocal: true}
}

func (c Config) ProxyServer() string {
	address := c.ProxyAddress
	if ip := parseIP(address); ip != nil && ip.To4() == nil {
		return fmt.Sprintf("[%s]:%d", address, c.ProxyPort)
	}
	return fmt.Sprintf("%s:%d", address, c.ProxyPort)
}

func (c Config) ProxyOverride() string {
	entries := append([]string(nil), c.BypassAddresses...)
	if c.BypassLocal {
		entries = append(entries, "<local>")
	}
	return joinSemicolon(entries)
}
