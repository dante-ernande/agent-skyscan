// Package tray mostra o ícone do agente na bandeja do Windows (área de notificação), com menu e avisos.
// Nos outros sistemas não faz nada: lá o painel abre com "skyscan-agent painel".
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
