// Package service instala o agente para iniciar sozinho com o login do usuário, sem administrador:
//   - Windows: cópia em %LocalAppData%\Programs\SkyScanAgent + valor no registro HKCU\...\Run.
//     A cópia é marcada como programa "de janela" (subsistema GUI), então não abre terminal no login.
//   - macOS: LaunchAgent em ~/Library/LaunchAgents (launchd).
//   - Linux: serviço de usuário do systemd em ~/.config/systemd/user.
//
// As partes puras (textos dos arquivos, cabeçalho do executável) ficam aqui e são testadas.
package service

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Label identifica o agente no launchd/systemd/registro.
const (
	Label        = "com.skyscan.agent"
	SystemdName  = "skyscan-agent.service"
	WindowsValue = "SkyScanAgent"
)

// Installed descreve onde a instalação fica neste sistema.
type Installed struct {
	Exe    string // cópia do agente que roda em segundo plano
	Config string // plist / unit / chave do registro
}

// PatchGUI troca o subsistema de um executável Windows (PE) de console (3) para janela (2).
// Mesmo efeito de "editbin /subsystem:windows": o programa roda sem abrir terminal.
func PatchGUI(pe []byte) ([]byte, error) {
	if len(pe) < 0x40 || pe[0] != 'M' || pe[1] != 'Z' {
		return nil, errors.New("não é um executável do Windows")
	}
	peOff := int(binary.LittleEndian.Uint32(pe[0x3C:]))
	sub := peOff + 4 + 20 + 68 // assinatura "PE\0\0" + cabeçalho COFF + posição do Subsystem no cabeçalho opcional
	if peOff < 0 || sub+2 > len(pe) || string(pe[peOff:peOff+4]) != "PE\x00\x00" {
		return nil, errors.New("cabeçalho PE inválido")
	}
	out := append([]byte(nil), pe...)
	switch binary.LittleEndian.Uint16(out[sub:]) {
	case 2: // já é GUI
	case 3:
		binary.LittleEndian.PutUint16(out[sub:], 2)
	default:
		return nil, errors.New("subsistema inesperado")
	}
	return out, nil
}

// LaunchdPlist é o LaunchAgent do macOS: inicia no login e volta se cair.
func LaunchdPlist(exe, logPath string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>%s</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
		<string>rodar</string>
		<string>--fundo</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<true/>
	<key>StandardOutPath</key>
	<string>%s</string>
	<key>StandardErrorPath</key>
	<string>%s</string>
</dict>
</plist>
`, Label, xmlEscape(exe), xmlEscape(logPath), xmlEscape(logPath))
}

// SystemdUnit é o serviço de usuário do Linux.
func SystemdUnit(exe string) string {
	return fmt.Sprintf(`[Unit]
Description=SkyScan Agent (MAC dos aparelhos da rede para o app SkyScan)
After=network-online.target

[Service]
ExecStart="%s" rodar --fundo
Restart=on-failure
RestartSec=5

[Install]
WantedBy=default.target
`, strings.ReplaceAll(exe, `"`, `\"`))
}

// WindowsRunValue é o comando gravado em HKCU\Software\Microsoft\Windows\CurrentVersion\Run.
func WindowsRunValue(exe string) string { return `"` + exe + `" rodar --fundo` }

func xmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

// copyFile copia o próprio executável para [dst] (aplicando [transform], se houver).
func copyFile(src, dst string, transform func([]byte) ([]byte, error)) error {
	if same(src, dst) {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	data, err := io.ReadAll(in)
	_ = in.Close()
	if err != nil {
		return err
	}
	if transform != nil {
		if data, err = transform(data); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".novo"
	if err := os.WriteFile(tmp, data, 0o755); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

func same(a, b string) bool {
	ia, err1 := os.Stat(a)
	ib, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(ia, ib)
}
