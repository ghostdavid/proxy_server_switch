package uiapp

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"proxy_server_switch_go/internal/core"
)

type fakeBackend struct {
	state core.ProxyState
}

func (b *fakeBackend) Status() (core.ProxyState, error) { return b.state, nil }

func (b *fakeBackend) Enable(config core.Config) error {
	b.state = core.ProxyState{Enabled: true, Server: config.ProxyServer(), Override: config.ProxyOverride()}
	return nil
}

func (b *fakeBackend) Disable() error {
	b.state.Enabled = false
	return nil
}

func replaceInput(t *testing.T, tester *ui.Tester, label, value string) {
	t.Helper()
	if label == "代理端口" {
		bounds, ok := tester.Find(label)
		if !ok {
			t.Fatalf("number input %q not found", label)
		}
		tester.ClickAt(ui.Point{X: bounds.X + 20, Y: bounds.Y + bounds.H/2})
	} else if err := tester.Click(label); err != nil {
		t.Fatal(err)
	}
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Type(value)
}

func TestMainViewWorkflow(t *testing.T) {
	backend := &fakeBackend{}
	model := NewModel(backend, Options{ConfigPath: filepath.Join(t.TempDir(), "config.json")})
	model.sync = true
	tester := ui.NewTester(model.View, 760, 720)
	tester.Advance(32 * time.Millisecond)
	if !model.hasStatus.Peek() || model.state.Peek().Enabled {
		t.Fatalf("initial state = %+v, available = %v", model.state.Peek(), model.hasStatus.Peek())
	}

	replaceInput(t, tester, "代理 IP 地址", "invalid")
	if err := tester.Click("保存并开启代理"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(model.errorText.Peek(), "IPv4 或 IPv6") {
		t.Fatalf("validation error = %q", model.errorText.Peek())
	}
	if backend.state.Enabled {
		t.Fatal("invalid config enabled the proxy")
	}

	replaceInput(t, tester, "代理 IP 地址", "192.0.2.20")
	replaceInput(t, tester, "代理端口", "8080")
	if err := tester.Click("保存并开启代理"); err != nil {
		t.Fatal(err)
	}
	if !backend.state.Enabled || backend.state.Server != "192.0.2.20:8080" {
		t.Fatalf("enabled state = %+v", backend.state)
	}
	if model.dirty.Peek() {
		t.Fatal("saved config is still dirty")
	}
	loaded, err := core.LoadConfig(model.options.ConfigPath)
	if err != nil || loaded.ProxyAddress != "192.0.2.20" || loaded.ProxyPort != 8080 {
		t.Fatalf("saved config = %+v, %v", loaded, err)
	}

	if err := tester.Click("关闭代理"); err != nil {
		t.Fatal(err)
	}
	if backend.state.Enabled || backend.state.Server != "192.0.2.20:8080" {
		t.Fatalf("disabled state = %+v", backend.state)
	}

	if err := tester.Click("关于"); err != nil {
		t.Fatal(err)
	}
	if !model.aboutOpen.Peek() {
		t.Fatal("about dialog did not open")
	}
	if err := tester.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	if model.aboutOpen.Peek() {
		t.Fatal("about dialog did not close")
	}

	replaceInput(t, tester, "代理 IP 地址", "198.51.100.8")
	model.RequestExit()
	tester.Advance(200 * time.Millisecond)
	if !model.exitOpen.Peek() {
		t.Fatal("dirty exit did not ask for confirmation")
	}
	if err := tester.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if model.exitOpen.Peek() || backend.state.Enabled {
		t.Fatal("canceling exit changed the application state")
	}

	tester.Advance(3 * time.Second)
	if unread := tester.Untracked(); len(unread) != 0 {
		t.Fatalf("untracked reads: %v", unread)
	}
	if effects := tester.StaticEffects(); len(effects) != 0 {
		t.Fatalf("static effects: %v", effects)
	}
}
