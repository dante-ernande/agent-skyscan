//go:build !windows && !darwin && !linux

package service

import "errors"

var errUnsupported = errors.New("instalação automática só no Windows, macOS e Linux")

func Paths() Installed                            { return Installed{} }
func IsInstalled() bool                           { return false }
func Install(string, []string) (Installed, error) { return Installed{}, errUnsupported }
func Uninstall() error                            { return errUnsupported }
func RemoveFiles() error                          { return nil }
