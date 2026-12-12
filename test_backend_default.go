//go:build !e2e

package main

const automationBuild = false

func newUITestBackend() appBackend { return nil }
