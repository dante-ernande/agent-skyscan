//go:build !windows && !(darwin && cgo)

package tray

import (
	"context"
	"errors"
)

// Supported diz se há bandeja neste sistema.
func Supported() bool { return false }

// Run não faz nada fora do Windows.
func Run(context.Context, Config) error { return errors.New("sem ícone neste sistema") }

// Notify não faz nada fora do Windows.
func Notify(string, string) {}
