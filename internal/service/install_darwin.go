package service

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// Paths devolve onde a instalação fica.
func Paths() Installed {
	home, _ := os.UserHomeDir()
	return Installed{
		Exe:    filepath.Join(home, "Library", "Application Support", "skyscan-agent", "bin", "skyscan-agent"),
		Config: filepath.Join(home, "Library", "LaunchAgents", Label+".plist"),
	}
}

func logPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Logs", "skyscan-agent.log")
}

func domain() string { return fmt.Sprintf("gui/%d", os.Getuid()) }

// IsInstalled diz se o LaunchAgent existe.
func IsInstalled() bool {
	_, err := os.Stat(Paths().Config)
	return err == nil
}

// Install copia o agente, grava o LaunchAgent e o carrega (o launchd o inicia na hora e a cada login).
func Install(self string, extra []string) (Installed, error) {
	p := Paths()
	if err := copyFile(self, p.Exe, nil); err != nil {
		return p, err
	}
	if err := os.MkdirAll(filepath.Dir(p.Config), 0o755); err != nil {
		return p, err
	}
	if err := os.WriteFile(p.Config, []byte(LaunchdPlist(p.Exe, logPath(), extra)), 0o644); err != nil {
		return p, err
	}
	_ = exec.Command("launchctl", "bootout", domain()+"/"+Label).Run() // versão anterior, se houver
	if out, err := exec.Command("launchctl", "bootstrap", domain(), p.Config).CombinedOutput(); err != nil {
		return p, commandError("launchctl bootstrap", out, err)
	}
	return p, nil
}

// Uninstall descarrega e apaga o LaunchAgent (o launchd encerra o agente).
func Uninstall() error {
	p := Paths()
	_ = exec.Command("launchctl", "bootout", domain()+"/"+Label).Run()
	if err := os.Remove(p.Config); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// RemoveFiles apaga a cópia instalada.
func RemoveFiles() error { return os.RemoveAll(filepath.Dir(filepath.Dir(Paths().Exe))) }
