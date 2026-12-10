package arp

import (
	"context"
	"fmt"
	"net"
	"os/exec"
	"syscall"
	"unsafe"
)

var (
	iphlpapi       = syscall.NewLazyDLL("iphlpapi.dll")
	getIpNetTable2 = iphlpapi.NewProc("GetIpNetTable2")
	freeMibTable   = iphlpapi.NewProc("FreeMibTable")
)

func readSystem(ctx context.Context) ([]Entry, error) {
	if list, err := readTable2(); err == nil {
		return list, nil
	}
	out, err := exec.CommandContext(ctx, "arp", "-a").Output()
	if err != nil {
		return nil, err
	}
	return ParseWindows(string(out)), nil
}

// readTable2 chama GetIpNetTable2(AF_INET) e copia a tabela antes de liberá-la.
func readTable2() ([]Entry, error) {
	if err := getIpNetTable2.Find(); err != nil {
		return nil, err
	}
	var table *byte
	if r, _, _ := getIpNetTable2.Call(2, uintptr(unsafe.Pointer(&table))); r != 0 || table == nil {
		return nil, fmt.Errorf("GetIpNetTable2: %d", r)
	}
	defer freeMibTable.Call(uintptr(unsafe.Pointer(table)))
	n := int(le32(unsafe.Slice(table, 4)))
	b := unsafe.Slice(table, 8+n*winRowSize)
	names := map[uint32]string{}
	return ParseIpNetTable2(b, func(idx uint32) string {
		if name, ok := names[idx]; ok {
			return name
		}
		name := fmt.Sprint(idx)
		if it, err := net.InterfaceByIndex(int(idx)); err == nil {
			name = it.Name
		}
		names[idx] = name
		return name
	}), nil
}
