package uiapp

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"proxy_switch/internal/core"
)

type fakeBackend struct {
	state        core.ProxyState
	statusCalls  int
	enableCalls  int
	disableCalls int
}

func (b *fakeBackend) Status() (core.ProxyState, error) {
	b.statusCalls++
	return b.state, nil
}

func (b *fakeBackend) Enable(config core.Config) error {
	b.enableCalls++
	b.state = core.ProxyState{Enabled: true, Server: config.ProxyServer(), Override: config.ProxyOverride()}
	return nil
}

func (b *fakeBackend) Disable() error {
	b.disableCalls++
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

func TestStatusDoesNotRefreshPeriodically(t *testing.T) {
	backend := &fakeBackend{}
	model := NewModel(backend, Options{ConfigPath: filepath.Join(t.TempDir(), "config.json")})
	model.sync = true
	tester := ui.NewTester(model.View, 760, 720)
	tester.Advance(32 * time.Millisecond)
	if backend.statusCalls != 1 {
		t.Fatalf("initial status reads = %d, want 1", backend.statusCalls)
	}

	backend.state = core.ProxyState{Enabled: true, Server: "192.0.2.40:8080"}
	tester.Advance(5 * time.Second)
	if backend.statusCalls != 1 {
		t.Fatalf("status reads without user action = %d, want 1", backend.statusCalls)
	}
	if model.state.Peek().Enabled {
		t.Fatal("model state changed without a refresh")
	}

	if err := tester.Click("刷新状态"); err != nil {
		t.Fatal(err)
	}
	if backend.statusCalls != 2 {
		t.Fatalf("status reads after manual refresh = %d, want 2", backend.statusCalls)
	}
	if !model.state.Peek().Enabled || model.state.Peek().Server != backend.state.Server {
		t.Fatalf("manually refreshed state = %+v, want %+v", model.state.Peek(), backend.state)
	}
}

func TestVersionOnlyAppearsInAbout(t *testing.T) {
	model := NewModel(&fakeBackend{}, Options{ConfigPath: filepath.Join(t.TempDir(), "config.json")})
	model.sync = true
	tester := ui.NewTester(model.View, 760, 720)
	tester.Advance(32 * time.Millisecond)
	if _, ok := tester.Find("v" + model.Version()); ok {
		t.Fatal("main window shows the software version")
	}

	if err := tester.Click("关于"); err != nil {
		t.Fatal(err)
	}
	tester.Advance(32 * time.Millisecond)
	if _, ok := tester.Find("Windows代理快捷设置 v" + model.Version()); !ok {
		t.Fatal("about dialog does not show the software version")
	}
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
	tester.Advance(saveDelay + 32*time.Millisecond)
	if !strings.Contains(model.saveError.Peek(), "IPv4 或 IPv6") {
		t.Fatalf("validation error = %q", model.saveError.Peek())
	}
	if err := tester.Click("开启代理"); err != nil {
		t.Fatal(err)
	}
	if backend.state.Enabled {
		t.Fatal("invalid config enabled the proxy")
	}

	replaceInput(t, tester, "代理 IP 地址", "192.0.2.20")
	replaceInput(t, tester, "代理端口", "8080")
	tester.Advance(saveDelay + 32*time.Millisecond)
	if model.dirty.Peek() || backend.enableCalls != 0 || backend.disableCalls != 0 {
		t.Fatal("edits should save independently of proxy actions")
	}
	if err := tester.Click("开启代理"); err != nil {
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

	replaceInput(t, tester, "代理 IP 地址", "198.51.100.")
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

func TestSwitchDoesNotSaveAndEditsDoNotApply(t *testing.T) {
	backend := &fakeBackend{}
	m, tt := switchView(t, backend)
	if _, ok := tt.Find("保存配置"); ok {
		t.Fatal("manual save button still present")
	}
	replaceInput(t, tt, "代理 IP 地址", "192.0.2.55")
	if err := tt.Click("开启代理"); err != nil {
		t.Fatal(err)
	}
	if backend.state.Server != "192.0.2.55:7890" {
		t.Fatalf("immediate enable used stale address: %+v", backend.state)
	}
	m.Toggle()
	m.Toggle()
	if _, err := os.Stat(m.options.ConfigPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("proxy action wrote a file before autosave: %v", err)
	}
	tt.Advance(saveDelay)
	replaceInput(t, tt, "例外地址，每行一个条目", "localhost\nLOCALHOST\nexample.org\n")
	tt.Advance(saveDelay)
	if m.dirty.Peek() || !strings.HasSuffix(m.bypassText.Peek(), "\n") {
		t.Fatal("normalization modified the active editor or left it dirty")
	}
	if err := tt.Click("请勿将代理服务器用于本地（Intranet）地址"); err != nil {
		t.Fatal(err)
	}
	config, err := core.LoadConfig(m.options.ConfigPath)
	if err != nil || config.ProxyOverride() != "localhost;example.org" || config.ProxyAddress != "192.0.2.55" {
		t.Fatalf("autosaved config = %+v, %v", config, err)
	}
	if backend.state.Override != "<local>" || backend.enableCalls != 2 || backend.disableCalls != 1 {
		t.Fatalf("editing changed the active proxy: %+v", backend)
	}
	replaceInput(t, tt, "代理 IP 地址", "invalid")
	tt.Advance(saveDelay)
	if err := tt.Click("关闭代理"); err != nil {
		t.Fatal(err)
	}
	config, err = core.LoadConfig(m.options.ConfigPath)
	if err != nil || config.ProxyAddress != "192.0.2.55" || backend.state.Enabled || m.saveError.Peek() == "" {
		t.Fatal("invalid input overwrote last good config, blocked disable, or lost validation error")
	}
}

func TestImmediateExitFlushesValidEdit(t *testing.T) {
	backend := &controlledBackend{fakeBackend: fakeBackend{state: core.ProxyState{Enabled: true}}, ignoreWrite: true}
	m, tt := switchView(t, backend)
	replaceInput(t, tt, "代理 IP 地址", "192.0.2.11")
	if err := tt.Click("退出"); err != nil {
		t.Fatal(err)
	}
	config, err := core.LoadConfig(m.options.ConfigPath)
	if err != nil || config.ProxyAddress != "192.0.2.11" || m.exitOpen.Peek() || m.pendingExit || !strings.Contains(m.errorText.Peek(), "退出未完成") {
		t.Fatalf("exit did not flush and check disable: %+v %v %s", config, err, m.errorText.Peek())
	}
}

func TestEditsWhileSaving(t *testing.T) {
	m, tt := switchView(t, &fakeBackend{})
	replaceInput(t, tt, "代理 IP 地址", "192.0.2.70")
	pending := m.form.Peek()
	m.saving = true
	replaceInput(t, tt, "代理 IP 地址", "192.0.2.80")
	tt.Advance(saveDelay)
	m.finishSave(pending, nil)
	config, err := core.LoadConfig(m.options.ConfigPath)
	if err != nil || m.saving || m.dirty.Peek() || config.ProxyAddress != "192.0.2.80" || m.address.Peek() != config.ProxyAddress {
		t.Fatalf("newer edit lost: %+v, %v", config, err)
	}
}
