package main

import "syscall"

// enableUTF8Console faz o console antigo do Windows (página 850) mostrar acentos.
func enableUTF8Console() {
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("SetConsoleOutputCP")
	if proc.Find() == nil {
		_, _, _ = proc.Call(65001)
	}
}
