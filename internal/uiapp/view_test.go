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
	state        core.ProxyState
	statusCalls  int
	enableCalls  int
	disableCalls int
	lastEnabled  core.Config
}

func (b *fakeBackend) Status() (core.ProxyState, error) {
	b.statusCalls++
	return b.state, nil
}

func (b *fakeBackend) Enable(config core.Config) error {
	b.enableCalls++
	b.lastEnabled = config
	b.state = core.ProxyState{Enabled: true, Server: config.ProxyServer(), Override: config.ProxyOverride()}
	return nil
}

func (b *fakeBackend) Disable() error {
	b.disableCalls++
	b.state.Enabled = false
	return nil
}

type fakeStartup struct {
	enabled []bool
	paths   []string
}

func (s *fakeStartup) SetAutoStart(executablePath string, enabled bool) error {
	s.paths = append(s.paths, executablePath)
	s.enabled = append(s.enabled, enabled)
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
	if _, ok := tester.Find("Windows 代理开关 v" + model.Version()); !ok {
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

func TestAutoStartSetting(t *testing.T) {
	backend := &fakeBackend{}
	startup := &fakeStartup{}
	model := NewModel(backend, Options{
		ConfigPath: filepath.Join(t.TempDir(), "config.json"), ExecutablePath: `C:\Program Files\ProxySwitch\proxy_server_switch_go.exe`, Startup: startup,
	})
	model.sync = true
	tester := ui.NewTester(model.View, 760, 720)
	tester.Advance(32 * time.Millisecond)

	if err := tester.Click("开机自启动"); err != nil {
		t.Fatal(err)
	}
	if !model.dirty.Peek() {
		t.Fatal("auto-start change is not marked dirty")
	}
	if err := tester.Click("保存配置"); err != nil {
		t.Fatal(err)
	}
	if len(startup.enabled) != 1 || !startup.enabled[0] || startup.paths[0] != model.options.ExecutablePath {
		t.Fatalf("startup registration = %#v, paths = %#v", startup.enabled, startup.paths)
	}
	loaded, err := core.LoadConfig(model.options.ConfigPath)
	if err != nil || !loaded.AutoStart {
		t.Fatalf("auto-start config = %+v, %v", loaded, err)
	}

	if err := tester.Click("开机自启动"); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click("保存配置"); err != nil {
		t.Fatal(err)
	}
	if len(startup.enabled) != 2 || startup.enabled[1] {
		t.Fatalf("startup removal = %#v", startup.enabled)
	}
	loaded, err = core.LoadConfig(model.options.ConfigPath)
	if err != nil || loaded.AutoStart {
		t.Fatalf("disabled auto-start config = %+v, %v", loaded, err)
	}
}

func TestEnableAtStartupUsesSavedConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	want := core.Config{
		ProxyAddress: "192.0.2.30", ProxyPort: 9090,
		BypassAddresses: []string{"localhost"}, BypassLocal: true, AutoStart: true,
	}
	if _, err := core.SaveConfig(want, path); err != nil {
		t.Fatal(err)
	}
	backend := &fakeBackend{state: core.ProxyState{Enabled: true, Server: "198.51.100.1:8080"}}
	model := NewModel(backend, Options{ConfigPath: path})
	model.sync = true
	model.address.Set("198.51.100.99")
	model.EnableAtStartup()

	if backend.enableCalls != 1 || backend.disableCalls != 0 {
		t.Fatalf("enable calls = %d, disable calls = %d", backend.enableCalls, backend.disableCalls)
	}
	if backend.lastEnabled.ProxyAddress != want.ProxyAddress || backend.lastEnabled.ProxyPort != want.ProxyPort {
		t.Fatalf("startup used config = %+v, want %+v", backend.lastEnabled, want)
	}
	if !model.state.Peek().Enabled || model.state.Peek().Server != "192.0.2.30:9090" {
		t.Fatalf("startup state = %+v", model.state.Peek())
	}
	if model.statusText.Peek() != "代理已按保存配置自动开启" {
		t.Fatalf("startup status = %q", model.statusText.Peek())
	}
}

func TestEnableAtStartupRequiresSavedSetting(t *testing.T) {
	backend := &fakeBackend{}
	model := NewModel(backend, Options{ConfigPath: filepath.Join(t.TempDir(), "config.json")})
	model.sync = true
	model.EnableAtStartup()
	if backend.enableCalls != 0 || backend.disableCalls != 0 {
		t.Fatalf("disabled auto-start performed proxy operations: %+v", backend)
	}
}

func TestConfigSaveFailureRollsBackAutoStart(t *testing.T) {
	startup := &fakeStartup{}
	model := NewModel(&fakeBackend{}, Options{
		ConfigPath: filepath.Join(t.TempDir(), "config.json"), ExecutablePath: `C:\ProxySwitch\proxy_server_switch_go.exe`, Startup: startup,
	})
	previous := model.saved
	config := previous
	config.AutoStart = true
	model.options.ConfigPath = t.TempDir()
	if _, err := model.persistConfig(config, previous); err == nil {
		t.Fatal("saving to a directory succeeded")
	}
	if len(startup.enabled) != 2 || !startup.enabled[0] || startup.enabled[1] {
		t.Fatalf("startup rollback = %#v, want [true false]", startup.enabled)
	}
}
