package arp

import (
	"context"
	"time"
)

// Read lê a tabela ARP do sistema em que o agente está rodando.
func Read(ctx context.Context) ([]Entry, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return readSystem(ctx)
}
