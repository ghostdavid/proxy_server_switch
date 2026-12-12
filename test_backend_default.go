//go:build !e2e

package main

import "proxy_server_switch_go/internal/core"

const automationBuild = false

func newUITestBackend() core.Backend { return nil }
