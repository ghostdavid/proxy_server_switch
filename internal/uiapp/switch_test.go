package uiapp

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"proxy_switch/internal/core"
)

type controlledBackend struct {
	fakeBackend
	readError   error
	ignoreWrite bool
}

func (b *controlledBackend) Status() (core.ProxyState, error) { return b.state, b.readError }
func (b *controlledBackend) Enable(c core.Config) error {
	if b.ignoreWrite {
		return nil
	}
	return b.fakeBackend.Enable(c)
}
func (b *controlledBackend) Disable() error {
	if b.ignoreWrite {
		return nil
	}
	return b.fakeBackend.Disable()
}

func switchView(t *testing.T, b core.Backend) (*Model, *ui.Tester) {
	t.Helper()
	m := NewModel(b, Options{ConfigPath: filepath.Join(t.TempDir(), "config.json")})
	m.sync = true
	tt := ui.NewTester(m.View, 760, 720)
	tt.Advance(32 * time.Millisecond)
	t.Cleanup(func() {
		if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
			t.Errorf("unexpected bindings %v %v", tt.Untracked(), tt.StaticEffects())
		}
	})
	return m, tt
}

func TestButtonHonorsLabelAfterExternalChange(t *testing.T) {
	b := &fakeBackend{}
	m, tt := switchView(t, b)
	b.state.Enabled = true
	if err := tt.Click("开启代理"); err != nil {
		t.Fatal(err)
	}
	if b.enableCalls != 1 || b.disableCalls != 0 {
		t.Fatal("button reversed the requested action")
	}
	b.state.Enabled = false
	if err := tt.Click("关闭代理"); err != nil {
		t.Fatal(err)
	}
	if b.enableCalls != 1 || b.disableCalls != 1 {
		t.Fatal("close button enabled proxy")
	}
	b.state.Enabled = true
	m.Toggle()
	if b.disableCalls != 2 || b.state.Enabled {
		t.Fatal("tray did not use current state")
	}
}

func TestUnknownStateAndMismatch(t *testing.T) {
	b := &controlledBackend{}
	m, tt := switchView(t, b)
	b.readError = errors.New("read failed")
	if err := tt.Click("开启代理"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("请刷新状态"); !ok || m.hasStatus.Peek() || m.busy.Peek() || !strings.Contains(m.errorText.Peek(), "read failed") {
		t.Fatalf("bad readback: %s", m.statusText.Peek())
	}
	m.ApplyButton()
	if b.enableCalls != 1 || b.disableCalls != 0 {
		t.Fatal("unknown state allowed a write")
	}
	b.readError = nil
	if err := tt.Click("刷新状态"); err != nil {
		t.Fatal(err)
	}
	if m.errorText.Peek() != "" {
		t.Fatal("stale error after refresh")
	}
	b.ignoreWrite = true
	if err := tt.Click("关闭代理"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m.errorText.Peek(), "仍处于开启") || !m.state.Peek().Enabled {
		t.Fatal("missed failed disable")
	}
	m.RequestExit()
	if m.exiting || m.busy.Peek() || m.closing {
		t.Fatal("failed exit left app blocked")
	}
	b.state.Enabled = false
	m.Toggle()
	if !strings.Contains(m.errorText.Peek(), "仍处于关闭") || m.state.Peek().Enabled {
		t.Fatal("missed failed enable")
	}
}

func TestPendingTrayClicksAndExit(t *testing.T) {
	b := &fakeBackend{}
	m, tt := switchView(t, b)
	m.beginOperation("busy")
	tt.Advance(32 * time.Millisecond)
	if _, ok := tt.Find("处理中…"); !ok {
		t.Fatal("no busy feedback")
	}
	m.Toggle()
	m.Toggle()
	m.Toggle()
	if b.enableCalls != 0 {
		t.Fatal("overlapping writes")
	}
	m.finishOperation()
	if b.enableCalls != 1 || !m.state.Peek().Enabled || m.busy.Peek() {
		t.Fatal("lost pending toggle")
	}
	m.beginOperation("busy")
	m.Toggle()
	m.Toggle()
	m.finishOperation()
	if b.disableCalls != 0 {
		t.Fatal("even click count changed state")
	}
	m.address.Set("invalid")
	m.beginOperation("busy")
	m.Toggle()
	m.RequestExit()
	m.Toggle()
	m.finishOperation()
	if !m.exitOpen.Peek() || b.disableCalls != 0 {
		t.Fatal("exit did not take priority")
	}
}
