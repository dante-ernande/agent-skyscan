package service

import (
	"os"
	"os/exec"
	"path/filepath"
)

// Paths devolve onde a instalação fica.
func Paths() Installed {
	home, _ := os.UserHomeDir()
	cfg, err := os.UserConfigDir()
	if err != nil {
		cfg = filepath.Join(home, ".config")
	}
	return Installed{
		Exe:    filepath.Join(home, ".local", "bin", "skyscan-agent"),
		Config: filepath.Join(cfg, "systemd", "user", SystemdName),
	}
}

// IsInstalled diz se o serviço de usuário existe.
func IsInstalled() bool {
	_, err := os.Stat(Paths().Config)
	return err == nil
}

// Install copia o agente, grava o serviço de usuário e o liga (inicia agora e a cada login).
// Para rodar também sem ninguém logado: "loginctl enable-linger" (pede senha de administrador).
func Install(self string, extra []string) (Installed, error) {
	p := Paths()
	if err := copyFile(self, p.Exe, nil); err != nil {
		return p, err
	}
	if err := os.MkdirAll(filepath.Dir(p.Config), 0o755); err != nil {
		return p, err
	}
	if err := os.WriteFile(p.Config, []byte(SystemdUnit(p.Exe, extra)), 0o644); err != nil {
		return p, err
	}
	if out, err := exec.Command("systemctl", "--user", "daemon-reload").CombinedOutput(); err != nil {
		return p, commandError("systemctl --user daemon-reload", out, err)
	}
	if out, err := exec.Command("systemctl", "--user", "enable", "--now", SystemdName).CombinedOutput(); err != nil {
		return p, commandError("systemctl --user enable", out, err)
	}
	_ = exec.Command("systemctl", "--user", "restart", SystemdName).Run() // pega a cópia nova numa atualização
	return p, nil
}

// Uninstall desliga e apaga o serviço (o systemd encerra o agente).
func Uninstall() error {
	p := Paths()
	_ = exec.Command("systemctl", "--user", "disable", "--now", SystemdName).Run()
	if err := os.Remove(p.Config); err != nil && !os.IsNotExist(err) {
		return err
	}
	_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
	return nil
}

// RemoveFiles apaga a cópia instalada.
func RemoveFiles() error { return os.Remove(Paths().Exe) }
