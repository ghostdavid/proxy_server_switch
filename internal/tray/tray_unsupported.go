//go:build !windows

package tray

import "errors"

type Tray struct{}

func New(_, _ []byte, _ string, actions Actions) *Tray {
	actions.Failed(errors.New("托盘仅支持 Windows。"))
	return &Tray{}
}
func (*Tray) Update(bool, string) {}
func (*Tray) Close()              {}
