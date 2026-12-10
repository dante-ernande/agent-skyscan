package service

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

const runKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`

// Paths devolve onde a instalação fica.
func Paths() Installed {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base, _ = os.UserConfigDir()
	}
	return Installed{Exe: filepath.Join(base, "Programs", "SkyScanAgent", "skyscan-agent.exe"), Config: runKey + `\` + WindowsValue}
}

// IsInstalled diz se o valor de início automático existe.
func IsInstalled() bool {
	return hidden(exec.Command("reg", "query", runKey, "/v", WindowsValue)).Run() == nil
}

// Install copia o agente (como programa sem janela), grava o início automático e o inicia agora.
func Install(self string, extra []string) (Installed, error) {
	p := Paths()
	if err := copyFile(self, p.Exe, PatchGUI); err != nil {
		return p, err
	}
	if out, err := hidden(exec.Command("reg", "add", runKey, "/v", WindowsValue, "/t", "REG_SZ", "/d", WindowsRunValue(p.Exe, extra), "/f")).CombinedOutput(); err != nil {
		return p, commandError("reg add", out, err)
	}
	cmd := exec.Command(p.Exe, RunArgs(extra)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000008 | 0x00000200} // DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP
	if err := cmd.Start(); err != nil {
		return p, err
	}
	_ = cmd.Process.Release()
	return p, nil
}

// Uninstall apaga o início automático; o executável é apagado por [RemoveFiles] depois de o agente sair.
func Uninstall() error {
	if !IsInstalled() {
		return nil
	}
	if out, err := hidden(exec.Command("reg", "delete", runKey, "/v", WindowsValue, "/f")).CombinedOutput(); err != nil {
		return commandError("reg delete", out, err)
	}
	return nil
}

// RemoveFiles apaga a pasta da cópia instalada.
func RemoveFiles() error { return os.RemoveAll(filepath.Dir(Paths().Exe)) }

func hidden(cmd *exec.Cmd) *exec.Cmd {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd
}
