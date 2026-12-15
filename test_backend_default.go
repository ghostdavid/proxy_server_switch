//go:build !e2e

package main

import "proxy_switch/internal/core"

const automationBuild = false

func newUITestBackend() core.Backend { return nil }
