//go:build windows

package core

import "testing"

func TestAutoStartCommand(t *testing.T) {
	path := `C:\Program Files\Proxy Switch\proxy_server_switch_go.exe`
	want := `"C:\Program Files\Proxy Switch\proxy_server_switch_go.exe" --autostart`
	if got := AutoStartCommand(path); got != want {
		t.Fatalf("AutoStartCommand = %q, want %q", got, want)
	}
}
