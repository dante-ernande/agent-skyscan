//go:build !windows

package arp

import (
	"context"
	"os"
	"os/exec"
	"runtime"
)

func readSystem(ctx context.Context) ([]Entry, error) {
	if runtime.GOOS == "linux" || runtime.GOOS == "android" {
		if out, err := exec.CommandContext(ctx, "ip", "-4", "-s", "neigh", "show").Output(); err == nil {
			return ParseIPNeigh(string(out)), nil
		}
		data, err := os.ReadFile("/proc/net/arp")
		if err != nil {
			return nil, err
		}
		return ParseLinuxProc(string(data)), nil
	}
	out, err := exec.CommandContext(ctx, "arp", "-an").Output()
	if err != nil {
		return nil, err
	}
	return ParseBSD(string(out)), nil
}
