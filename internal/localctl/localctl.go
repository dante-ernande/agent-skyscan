// Package localctl fala com o agente que já está rodando neste PC (em segundo plano ou noutro terminal):
// é o que fazem "skyscan-agent parear", "status" e "desinstalar".
package localctl

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/dante-ernande/agent-skyscan/internal/server"
)

// ErrNotRunning: ninguém respondeu na porta (o agente não está rodando).
var ErrNotRunning = errors.New("o agente não está rodando neste PC")

var client = &http.Client{Timeout: 5 * time.Second}

func do(port int, method, path string, out any) error {
	req, _ := http.NewRequest(method, fmt.Sprintf("http://127.0.0.1:%d%s", port, path), nil)
	req.Header.Set(server.LocalHeader, "1")
	resp, err := client.Do(req)
	if err != nil {
		return ErrNotRunning
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("o agente respondeu %d", resp.StatusCode)
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

// Status do agente rodando.
func Status(port int) (server.LocalStatus, error) {
	var s server.LocalStatus
	err := do(port, http.MethodGet, "/v1/local/status", &s)
	return s, err
}

// Code pede um código de pareamento novo ao agente rodando.
func Code(port int) (server.LocalCode, error) {
	var c server.LocalCode
	err := do(port, http.MethodPost, "/v1/local/code", &c)
	return c, err
}

// Forget desparea todos os celulares no agente rodando.
func Forget(port int) error { return do(port, http.MethodPost, "/v1/local/forget", nil) }

// Running diz se há um agente respondendo na porta.
func Running(port int) bool {
	_, err := Status(port)
	return err == nil
}

// Quit pede ao agente para encerrar e espera a porta liberar (até [wait]).
func Quit(port int, wait time.Duration) error {
	if err := do(port, http.MethodPost, "/v1/local/quit", nil); err != nil {
		return err
	}
	return WaitStopped(port, wait)
}

// WaitStopped espera o agente parar de responder.
func WaitStopped(port int, wait time.Duration) error {
	end := time.Now().Add(wait)
	for time.Now().Before(end) {
		if !Running(port) {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return errors.New("o agente não encerrou a tempo")
}

// WaitRunning espera o agente começar a responder.
func WaitRunning(port int, wait time.Duration) bool {
	end := time.Now().Add(wait)
	for time.Now().Before(end) {
		if Running(port) {
			return true
		}
		time.Sleep(250 * time.Millisecond)
	}
	return false
}
