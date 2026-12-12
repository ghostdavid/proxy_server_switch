package buildinfo

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var version string

var Version = strings.TrimSpace(version)

var Signature = "Local"
