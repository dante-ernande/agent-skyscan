// Package tray mostra o ícone do agente na bandeja do Windows ou na barra de menus do macOS, com menu e avisos.
// Run tem de ser chamado na goroutine principal (no macOS o Cocoa só roda na thread principal) e volta quando
// ctx acaba. No Linux (e no macOS compilado sem cgo) não há ícone: o painel abre com "skyscan-agent painel".
package tray

// Item é uma linha do menu; Label vazio = separador.
type Item struct {
	Label    string
	Disabled bool
	Default  bool // em negrito; é o que o clique simples no ícone faz
	Action   func()
}

// Config diz o que mostrar. As funções são chamadas na hora (o menu e a dica sempre atuais).
type Config struct {
	Tooltip func() string
	Menu    func() []Item
	OnClick func()
}
