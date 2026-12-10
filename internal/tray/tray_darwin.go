//go:build darwin && cgo

package tray

/*
#include <stdlib.h>
*/
import "C"

import (
	"context"
	"errors"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/dante-ernande/agent-skyscan/internal/assets"
)

// O Cocoa só roda na thread principal: prende a goroutine principal nela desde o início do programa.
func init() { runtime.LockOSThread() }

var state struct {
	mu      sync.Mutex
	cfg     Config
	items   []Item
	running bool
}

// Supported diz se há ícone neste sistema.
func Supported() bool { return true }

// Run mostra o ícone na barra de menus até ctx acabar. Tem de ser chamado na goroutine principal.
func Run(ctx context.Context, c Config) error {
	if !canRun() {
		return errors.New("sem sessão gráfica (ninguém logado na tela): sem ícone na barra de menus")
	}
	state.mu.Lock()
	if state.running {
		state.mu.Unlock()
		return errors.New("o ícone já está rodando")
	}
	state.running, state.cfg = true, c
	state.mu.Unlock()
	go func() { <-ctx.Done(); stopLoop() }()
	x1, x2 := assets.MenubarPNG()
	runLoop(x1, x2) // volta quando ctx acaba
	return nil
}

// Notify mostra uma notificação do macOS (pela Central de Notificações, via osascript).
func Notify(title, text string) {
	q := func(s string) string { return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"` }
	cmd := exec.Command("osascript", "-e", "display notification "+q(text)+" with title "+q(title))
	if cmd.Start() == nil {
		go func() { _ = cmd.Wait() }()
	}
}

//export goTrayMenu
func goTrayMenu() *C.char {
	state.mu.Lock()
	build := state.cfg.Menu
	state.mu.Unlock()
	var items []Item
	if build != nil {
		items = build()
	}
	state.mu.Lock()
	state.items = items
	state.mu.Unlock()
	return C.CString(menuSpec(items))
}

// menuSpec escreve o menu para o lado Objective-C: "índice<TAB>marcas<TAB>texto" por linha.
func menuSpec(items []Item) string {
	var b strings.Builder
	for i, it := range items {
		flags := "-"
		switch {
		case it.Label == "":
			flags = "s"
		case it.Disabled:
			flags = "d"
		}
		label := strings.NewReplacer("\t", " ", "\n", " ").Replace(it.Label)
		b.WriteString(strconv.Itoa(i) + "\t" + flags + "\t" + label + "\n")
	}
	return b.String()
}

//export goTrayAction
func goTrayAction(i C.int) {
	state.mu.Lock()
	items := state.items
	state.mu.Unlock()
	if n := int(i); n >= 0 && n < len(items) && items[n].Action != nil && !items[n].Disabled {
		go items[n].Action()
	}
}

//export goTrayTooltip
func goTrayTooltip() *C.char {
	state.mu.Lock()
	f := state.cfg.Tooltip
	state.mu.Unlock()
	tip := "SkyScan Agent"
	if f != nil {
		tip = f()
	}
	return C.CString(tip)
}
