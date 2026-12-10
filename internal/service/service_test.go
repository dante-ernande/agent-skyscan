package service

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakePE monta só o necessário de um cabeçalho PE: "MZ", e_lfanew, "PE\0\0" e o Subsystem.
func fakePE(subsystem uint16) []byte {
	b := make([]byte, 0x200)
	b[0], b[1] = 'M', 'Z'
	binary.LittleEndian.PutUint32(b[0x3C:], 0x80)
	copy(b[0x80:], "PE\x00\x00")
	binary.LittleEndian.PutUint16(b[0x80+4+20+68:], subsystem)
	return b
}

func TestPatchGUI(t *testing.T) {
	in := fakePE(3)
	out, err := PatchGUI(in)
	if err != nil {
		t.Fatal(err)
	}
	if got := binary.LittleEndian.Uint16(out[0x80+4+20+68:]); got != 2 {
		t.Fatalf("subsistema %d", got)
	}
	if binary.LittleEndian.Uint16(in[0x80+4+20+68:]) != 3 {
		t.Fatal("alterou a entrada")
	}
	if _, err := PatchGUI(fakePE(2)); err != nil {
		t.Fatal("já GUI deveria passar")
	}
	if _, err := PatchGUI([]byte("ELF")); err == nil {
		t.Fatal("aceitou arquivo que não é PE")
	}
	if _, err := PatchGUI(fakePE(9)); err == nil {
		t.Fatal("aceitou subsistema estranho")
	}
}

// O executável real deste teste (no Windows) tem de ser um PE de console que vira GUI.
func TestPatchGUIOnRealBinary(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("só no Windows")
	}
	exe, _ := os.Executable()
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PatchGUI(data); err != nil {
		t.Fatal(err)
	}
}

func TestLaunchdPlist(t *testing.T) {
	p := LaunchdPlist("/Users/a&b/skyscan-agent", "/tmp/log", []string{"-nome", "PC <sala>"})
	for _, want := range []string{"<string>com.skyscan.agent</string>", "<string>/Users/a&amp;b/skyscan-agent</string>", "<string>--fundo</string>",
		"<string>-nome</string>\n\t\t<string>PC &lt;sala&gt;</string>\n\t</array>", "<key>RunAtLoad</key>",
		"<key>SuccessfulExit</key>\n\t\t<false/>"} { // "Encerrar" vale até o próximo login
		if !strings.Contains(p, want) {
			t.Fatalf("faltou %q em\n%s", want, p)
		}
	}
}

func TestSystemdUnit(t *testing.T) {
	u := SystemdUnit("/home/ana/.local/bin/skyscan-agent", []string{"-nome", `PC "50%" $HOME`})
	if !strings.Contains(u, `ExecStart="/home/ana/.local/bin/skyscan-agent" "rodar" "--fundo" "-nome" "PC \"50%%\" $$HOME"`) || !strings.Contains(u, "WantedBy=default.target") {
		t.Fatal(u)
	}
}

func TestWindowsRunValue(t *testing.T) {
	if got := WindowsRunValue(`C:\Users\a b\skyscan-agent.exe`, nil); got != `"C:\Users\a b\skyscan-agent.exe" rodar --fundo` {
		t.Fatal(got)
	}
	got := WindowsRunValue(`C:\a.exe`, []string{"-nome", `PC "da" sala`, "-dados", `D:\pasta com espaço\`})
	if want := `"C:\a.exe" rodar --fundo -nome "PC \"da\" sala" -dados "D:\pasta com espaço\\"`; got != want {
		t.Fatalf("\n got %s\nwant %s", got, want)
	}
}

func TestCopyFileTransformsAndSkipsSelf(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a")
	_ = os.WriteFile(src, []byte("abc"), 0o644)
	dst := filepath.Join(dir, "sub", "b")
	if err := copyFile(src, dst, func(b []byte) ([]byte, error) { return append(b, 'd'), nil }); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dst); string(got) != "abcd" {
		t.Fatalf("%q", got)
	}
	if err := copyFile(dst, dst, func([]byte) ([]byte, error) { t.Fatal("não deveria copiar sobre si mesmo"); return nil, nil }); err != nil {
		t.Fatal(err)
	}
}
