package core

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestNormalizeConfig(t *testing.T) {
	config, err := NormalizeConfig(Config{
		ProxyAddress: " [2001:0db8:0:0:0:0:0:1] ", ProxyPort: 8080,
		BypassAddresses: []string{" localhost ", "LOCALHOST", "<local>", "10.*", "", "192.168.*"},
		BypassLocal:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if config.ProxyAddress != "2001:db8::1" {
		t.Fatalf("ProxyAddress = %q", config.ProxyAddress)
	}
	if config.ProxyServer() != "[2001:db8::1]:8080" {
		t.Fatalf("ProxyServer = %q", config.ProxyServer())
	}
	wantBypass := []string{"localhost", "10.*", "192.168.*"}
	if !reflect.DeepEqual(config.BypassAddresses, wantBypass) {
		t.Fatalf("BypassAddresses = %#v, want %#v", config.BypassAddresses, wantBypass)
	}
	if got := config.ProxyOverride(); got != "localhost;10.*;192.168.*;<local>" {
		t.Fatalf("ProxyOverride = %q", got)
	}
}

func TestNormalizeConfigRejectsInvalidInput(t *testing.T) {
	for _, config := range []Config{
		{ProxyAddress: "proxy.example.com", ProxyPort: 8080},
		{ProxyAddress: "127.0.0.1:8080", ProxyPort: 8080},
		{ProxyAddress: "127.0.0.1", ProxyPort: 0},
		{ProxyAddress: "127.0.0.1", ProxyPort: 65536},
	} {
		if _, err := NormalizeConfig(config); err == nil {
			t.Fatalf("NormalizeConfig(%+v) succeeded, want error", config)
		}
	}
}

func TestConfigRoundTripAndAtomicReplacement(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "config.json")
	if config, err := LoadConfig(path); err != nil || !reflect.DeepEqual(config, DefaultConfig()) {
		t.Fatalf("missing config = %+v, %v", config, err)
	}
	want := Config{
		ProxyAddress: "192.0.2.10", ProxyPort: 8080,
		BypassAddresses: []string{"localhost", "192.168.*"}, BypassLocal: true, AutoStart: true,
	}
	if _, err := SaveConfig(want, path); err != nil {
		t.Fatal(err)
	}
	got, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("LoadConfig = %+v, want %+v", got, want)
	}

	want.ProxyAddress = "2001:db8::2"
	want.ProxyPort = 9090
	if _, err := SaveConfig(want, path); err != nil {
		t.Fatal(err)
	}
	got, err = LoadConfig(path)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("replaced config = %+v, %v; want %+v", got, err, want)
	}

	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	invalid := want
	invalid.ProxyAddress = "invalid"
	if _, err := SaveConfig(invalid, path); err == nil {
		t.Fatal("invalid config was saved")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatal("invalid save changed the existing config")
	}
	temporary, err := filepath.Glob(filepath.Join(directory, ".proxy-switch-*.tmp"))
	if err != nil || len(temporary) != 0 {
		t.Fatalf("temporary files = %v, %v", temporary, err)
	}
}

func TestLoadConfigRejectsMissingOrInvalidFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"ProxyAddress":"127.0.0.1"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(path); err == nil || !strings.Contains(err.Error(), "缺少字段") {
		t.Fatalf("missing field error = %v", err)
	}
	if err := os.WriteFile(path, []byte(`{"ProxyAddress":"127.0.0.1","ProxyPort":7890,"BypassAddresses":[],"BypassLocal":"true"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(path); err == nil || !strings.Contains(err.Error(), "BypassLocal") {
		t.Fatalf("invalid bool error = %v", err)
	}
	if err := os.WriteFile(path, []byte(`{"ProxyAddress":"127.0.0.1","ProxyPort":7890,"BypassAddresses":[],"BypassLocal":null}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(path); err == nil || !strings.Contains(err.Error(), "BypassLocal") {
		t.Fatalf("null bool error = %v", err)
	}
}

func TestLoadConfigDefaultsAutoStartForOldConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	data := `{"ProxyAddress":"127.0.0.1","ProxyPort":7890,"BypassAddresses":[],"BypassLocal":true}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	config, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if config.AutoStart {
		t.Fatal("old config enabled auto-start")
	}
}

func TestLoadConfigRejectsInvalidAutoStart(t *testing.T) {
	for _, value := range []string{`"true"`, `null`} {
		path := filepath.Join(t.TempDir(), "config.json")
		data := `{"ProxyAddress":"127.0.0.1","ProxyPort":7890,"BypassAddresses":[],"BypassLocal":true,"AutoStart":` + value + `}`
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadConfig(path); err == nil || !strings.Contains(err.Error(), "AutoStart") {
			t.Fatalf("AutoStart %s error = %v", value, err)
		}
	}
}
