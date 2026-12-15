//go:build !windows

package core

import (
	"errors"
	"os"
)

func replaceFile(source, destination string) error {
	if err := os.Rename(source, destination); err != nil {
		return err
	}
	return nil
}

type Service struct{}

func NewService() *Service { return &Service{} }

func (s *Service) Status() (ProxyState, error) {
	return ProxyState{}, errors.New("Windows代理快捷开关仅支持 Windows。")
}

func (s *Service) Enable(Config) error {
	return errors.New("Windows代理快捷开关仅支持 Windows。")
}

func (s *Service) Disable() error {
	return errors.New("Windows代理快捷开关仅支持 Windows。")
}
