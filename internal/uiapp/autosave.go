package uiapp

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"proxy_switch/internal/core"
)

const saveDelay = 300 * time.Millisecond

func loadErrorMessage(err error) string {
	return "配置读取失败，已载入默认值。修改后将自动保存。\n" + err.Error()
}

type configForm struct {
	address, bypassText string
	port                int
	bypassLocal         bool
}

func (f configForm) normalized() (core.Config, error) {
	text := strings.ReplaceAll(f.bypassText, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return core.NormalizeConfig(core.Config{
		ProxyAddress: f.address, ProxyPort: f.port,
		BypassAddresses: strings.Split(text, "\n"), BypassLocal: f.bypassLocal,
	})
}

func (m *Model) watchConfig() {
	initial := true
	ui.Watch(m.form.Get, func(form, prev configForm) {
		if initial {
			initial = false
			return
		}
		m.stopSaveTimer()
		m.saveError.Set("")
		if !m.dirty.Peek() && !m.saving {
			if m.configErr != nil {
				m.saveError.Set(loadErrorMessage(m.configErr))
			}
			return
		}
		if form.bypassLocal != prev.bypassLocal {
			m.autoSave()
			return
		}
		m.cancelSave = m.context.After(saveDelay, func() {
			m.cancelSave = nil
			m.autoSave()
		})
	})
}

func (m *Model) stopSaveTimer() {
	if m.cancelSave != nil {
		m.cancelSave()
		m.cancelSave = nil
	}
}

func (m *Model) autoSave() {
	if m.closed || m.closing || m.exiting || m.saving || !m.dirty.Peek() {
		return
	}
	form := m.form.Peek()
	config, err := form.normalized()
	if err != nil {
		m.saveError.Set(err.Error())
		m.resumeExit()
		return
	}
	m.saving = true
	m.run(func() {
		_, err := core.SaveConfig(config, m.options.ConfigPath)
		m.post(func() { m.finishSave(form, err) })
	})
}

func (m *Model) finishSave(form configForm, err error) {
	if m.closed || m.exiting {
		return
	}
	m.saving = false
	if err == nil {
		m.configErr = nil
		m.savedForm.Set(form)
	}
	if m.form.Peek() != form {
		if m.cancelSave == nil && m.dirty.Peek() {
			m.autoSave()
		}
	} else if err != nil {
		m.saveError.Set(err.Error())
	}
	m.resumeExit()
}

func (m *Model) resumeExit() {
	if m.pendingExit && !m.busy.Peek() && !m.saving {
		m.pendingExit = false
		m.RequestExit()
	}
}
