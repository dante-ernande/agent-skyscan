package assets

import (
	"bytes"
	"image/png"
	"testing"
)

func TestIconPNG(t *testing.T) {
	for px, want := range map[int]int{1: 16, 16: 16, 17: 20, 30: 32, 200: 180} {
		img, err := png.Decode(bytes.NewReader(IconPNG(px)))
		if err != nil {
			t.Fatal(px, err)
		}
		if got := img.Bounds().Dx(); got != want {
			t.Fatalf("IconPNG(%d) = %d px, queria %d", px, got, want)
		}
	}
}

func TestMenubarPNG(t *testing.T) {
	x1, x2 := MenubarPNG()
	for want, b := range map[int][]byte{18: x1, 36: x2} {
		img, err := png.Decode(bytes.NewReader(b))
		if err != nil || img.Bounds().Dx() != want {
			t.Fatalf("menubar %d: %v", want, err)
		}
	}
}

func TestVendor(t *testing.T) {
	if v := Vendor("00:00:02:12:34:56"); v != "Xerox" {
		t.Fatalf("Xerox: %q", v)
	}
	if v := Vendor("7e:b4:fa:ed:fe:be"); v != "MAC aleatório" {
		t.Fatalf("aleatório: %q", v)
	}
	if v := Vendor("x"); v != "" {
		t.Fatalf("inválido: %q", v)
	}
}
