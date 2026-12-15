package buildinfo

import (
	_ "embed"
	"strings"
)

const (
	Name        = "proxy_switch"
	DisplayName = "Windows代理快捷设置"
)

//go:embed VERSION
var version string

var Version = strings.TrimSpace(version)

var Signature = "Local"
