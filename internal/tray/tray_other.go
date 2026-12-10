//go:build !windows

package tray

import (
	"context"
	"errors"
)

// Supported diz se há bandeja neste sistema.
func Supported() bool { return false }

// Run não faz nada fora do Windows.
func Run(context.Context, Config) error { return errors.New("bandeja só no Windows") }

// Notify não faz nada fora do Windows.
func Notify(string, string) {}
