package arp

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"time"
)

// Read lê a tabela ARP do sistema em que o agente está rodando.
func Read(ctx context.Context) ([]Entry, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	switch runtime.GOOS {
	case "windows":
		out, err := exec.CommandContext(ctx, "arp", "-a").Output()
		if err != nil {
			return nil, err
		}
		return ParseWindows(string(out)), nil
	case "linux", "android":
		data, err := os.ReadFile("/proc/net/arp")
		if err != nil {
			return nil, err
		}
		return ParseLinuxProc(string(data)), nil
	default: // darwin, freebsd, openbsd...
		out, err := exec.CommandContext(ctx, "arp", "-an").Output()
		if err != nil {
			return nil, err
		}
		return ParseBSD(string(out)), nil
	}
}
