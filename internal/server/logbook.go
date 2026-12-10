package server

import "sync"

// LogBook guarda as últimas mensagens do agente (para o painel), sem crescer.
type LogBook struct {
	mu    sync.Mutex
	lines []string
	Max   int
}

// Add guarda uma linha (as mais velhas saem depois de Max, padrão 60).
func (b *LogBook) Add(line string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	max := b.Max
	if max <= 0 {
		max = 60
	}
	b.lines = append(b.lines, line)
	if over := len(b.lines) - max; over > 0 {
		b.lines = append([]string(nil), b.lines[over:]...)
	}
}

// Lines devolve uma cópia, da mais velha para a mais nova.
func (b *LogBook) Lines() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.lines...)
}
