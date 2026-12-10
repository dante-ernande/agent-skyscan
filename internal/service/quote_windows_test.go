package service

import (
	"syscall"
	"testing"
	"unsafe"
)

// O próprio Windows (CommandLineToArgvW) separa a linha gravada na chave Executar de volta nos mesmos argumentos.
func TestWindowsRunValueRoundTrip(t *testing.T) {
	extra := []string{"-nome", `PC "da" sala`, "-dados", `D:\pasta com espaço\`, "-porta", "47614", `a\\"b`, ""}
	line := WindowsRunValue(`C:\Users\a b\skyscan-agent.exe`, extra)
	p, _ := syscall.UTF16PtrFromString(line)
	var n int32
	argv, err := syscall.CommandLineToArgv(p, &n)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.LocalFree(syscall.Handle(uintptr(unsafe.Pointer(argv))))
	want := append([]string{`C:\Users\a b\skyscan-agent.exe`}, RunArgs(extra)...)
	if int(n) != len(want) {
		t.Fatalf("%d args, queria %d: %s", n, len(want), line)
	}
	for i := range want {
		if got := syscall.UTF16ToString((*argv[i])[:]); got != want[i] {
			t.Fatalf("arg %d = %q, queria %q (%s)", i, got, want[i], line)
		}
	}
}
