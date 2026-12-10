//go:build windows

package tray

import (
	"testing"
	"unsafe"
)

// Os tamanhos têm de bater com os do Windows, senão Shell_NotifyIcon e RegisterClassEx recusam.
func TestStructSizes(t *testing.T) {
	want := map[string][2]uintptr{ // 64 bits, 32 bits
		"NOTIFYICONDATAW": {976, 956},
		"WNDCLASSEXW":     {80, 48},
		"MSG":             {48, 28},
		"ICONINFO":        {32, 20},
	}
	got := map[string]uintptr{
		"NOTIFYICONDATAW": unsafe.Sizeof(notifyIconData{}),
		"WNDCLASSEXW":     unsafe.Sizeof(wndClassEx{}),
		"MSG":             unsafe.Sizeof(msg{}),
		"ICONINFO":        unsafe.Sizeof(iconInfo{}),
	}
	i := 0
	if unsafe.Sizeof(uintptr(0)) == 4 {
		i = 1
	}
	for name, sizes := range want {
		if got[name] != sizes[i] {
			t.Errorf("%s: %d bytes, o Windows espera %d", name, got[name], sizes[i])
		}
	}
	if unsafe.Sizeof(bitmapInfoHeader{}) != 40 {
		t.Error("BITMAPINFOHEADER")
	}
}

func TestIconAndTooltipText(t *testing.T) {
	w, h, pix := iconBGRA(16)
	if w != 16 || h != 16 || len(pix) != 16*16*4 {
		t.Fatalf("ícone %dx%d %d bytes", w, h, len(pix))
	}
	if icon := makeIcon(32); icon == 0 {
		t.Fatal("CreateIconIndirect falhou")
	} else {
		pDestroyIcon.Call(icon)
	}
	var tip [8]uint16
	copyUTF16(tip[:], "SkyScan Agent")
	if tip[7] != 0 || string(rune(tip[0])) != "S" {
		t.Fatalf("dica cortada errado: %v", tip)
	}
}
