package main

import (
	"bytes"
	"image/png"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestAutoStartRequested(t *testing.T) {
	for _, test := range []struct {
		args []string
		want bool
	}{
		{args: nil, want: false},
		{args: []string{"--other"}, want: false},
		{args: []string{"--other", "--autostart"}, want: true},
	} {
		if got := autoStartRequested(test.args); got != test.want {
			t.Errorf("autoStartRequested(%q) = %v, want %v", test.args, got, test.want)
		}
	}
}

func TestTrayIconsAre32Pixels(t *testing.T) {
	for _, test := range []struct {
		name string
		data []byte
	}{
		{name: "proxy on", data: proxyOnTrayIcon},
		{name: "proxy off", data: proxyOffTrayIcon},
	} {
		t.Run(test.name, func(t *testing.T) {
			config, err := png.DecodeConfig(bytes.NewReader(test.data))
			if err != nil {
				t.Fatalf("decode tray icon: %v", err)
			}
			if config.Width != 32 || config.Height != 32 {
				t.Fatalf("tray icon dimensions = %dx%d, want 32x32", config.Width, config.Height)
			}
		})
	}
}

func TestAppIconSVG(t *testing.T) {
	if _, err := ui.ParseSVG(appIconSVG); err != nil {
		t.Fatalf("parse app icon SVG: %v", err)
	}
}
