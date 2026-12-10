// Package server responde ao app SkyScan: descoberta por UDP e API HTTP (ver docs/PROTOCOLO.md).
package server

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/dante-ernande/agent-skyscan/internal/arp"
	"github.com/dante-ernande/agent-skyscan/internal/lan"
	"github.com/dante-ernande/agent-skyscan/internal/pairing"
)

// Port padrão (TCP para a API, UDP para a descoberta).
const Port = 47613

// Protocol é a versão do protocolo; o app recusa agentes com versão maior que a que conhece.
const Protocol = 1

// DiscoverPrefix é o que o app manda por broadcast UDP para achar agentes.
const DiscoverPrefix = "SKYSCAN?"

// Info descreve o agente (resposta da descoberta e de GET /v1/info).
type Info struct {
	App      string `json:"app"`
	Protocol int    `json:"v"`
	ID       string `json:"id"`
	Name     string `json:"name"`
	Version  string `json:"version"`
	OS       string `json:"os"`
	Port     int    `json:"port"`
}

// Neighbors é a resposta de GET /v1/neighbors.
type Neighbors struct {
	ID        string      `json:"id"`
	Name      string      `json:"name"`
	Time      int64       `json:"time"`
	Swept     bool        `json:"swept"`
	Self      []lan.Iface `json:"self"`
	Neighbors []arp.Entry `json:"neighbors"`
}

// Source é de onde vêm os dados (trocado nos testes).
type Source struct {
	Local func() []lan.Iface
	Read  func(context.Context) ([]arp.Entry, error)
	Wake  func(context.Context, []lan.Iface)
}

// SystemSource lê do sistema de verdade.
func SystemSource() Source {
	return Source{
		Local: lan.Local,
		Read:  arp.Read,
		Wake: func(ctx context.Context, ifs []lan.Iface) {
			for _, it := range ifs {
				lan.Wake(ctx, lan.Targets(it.IP, it.Prefix), 0)
			}
			select {
			case <-ctx.Done():
			case <-time.After(1500 * time.Millisecond):
			}
		},
	}
}

// Server junta tudo.
type Server struct {
	Info  Info
	Store *pairing.Store
	Src   Source
	Logf  func(format string, args ...any)

	// SweepEvery evita varrer a rede a cada pedido (o app pede a cada scan).
	SweepEvery time.Duration

	mu        sync.Mutex
	lastSweep time.Time
}

// Handler devolve as rotas HTTP, já com o filtro de rede local.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/info", s.info)
	mux.HandleFunc("POST /v1/pair", s.pair)
	mux.HandleFunc("DELETE /v1/pair", s.auth(s.unpair))
	mux.HandleFunc("GET /v1/neighbors", s.auth(s.neighbors))
	return localOnly(mux)
}

// localOnly recusa quem não está numa rede privada (caso o PC esteja exposto na internet).
func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLocal(r.RemoteAddr) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "not_local"})
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		next.ServeHTTP(w, r)
	})
}

func isLocal(remote string) bool {
	ap, err := netip.ParseAddrPort(remote)
	if err != nil {
		return false
	}
	a := ap.Addr().Unmap()
	return a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast()
}

func (s *Server) info(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.Info)
}

func (s *Server) pair(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code   string `json:"code"`
		Client string `json:"client"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad_request"})
		return
	}
	token, left, err := s.Store.Pair(strings.TrimSpace(body.Code), strings.TrimSpace(body.Client))
	switch {
	case err == nil:
		s.Logf("Pareado: %s", body.Client)
		writeJSON(w, http.StatusOK, map[string]any{"token": token, "id": s.Info.ID, "name": s.Info.Name})
	case errors.Is(err, pairing.ErrBadCode):
		s.Logf("Código errado vindo de %s (%d tentativas restantes)", hostOf(r.RemoteAddr), left)
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "bad_code", "left": left})
	case errors.Is(err, pairing.ErrLocked):
		s.Logf("Código cancelado depois de %d tentativas erradas. Aperte Enter para gerar outro.", pairing.MaxAttempts)
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "locked"})
	case errors.Is(err, pairing.ErrNoCode):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "no_code"})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "internal"})
	}
}

type authed func(w http.ResponseWriter, r *http.Request, client, token string)

func (s *Server) auth(next authed) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		client, ok := s.Store.Check(strings.TrimSpace(token))
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
			return
		}
		next(w, r, client, token)
	}
}

func (s *Server) unpair(w http.ResponseWriter, _ *http.Request, client, token string) {
	if err := s.Store.Forget(token); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "internal"})
		return
	}
	s.Logf("Despareado: %s", client)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) neighbors(w http.ResponseWriter, r *http.Request, client, _ string) {
	self := s.Src.Local()
	swept := false
	if r.URL.Query().Get("sweep") == "1" {
		swept = s.sweep(r.Context(), self)
	}
	list, err := s.Src.Read(r.Context())
	if err != nil {
		s.Logf("Erro ao ler a tabela ARP: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "arp_failed"})
		return
	}
	if list == nil {
		list = []arp.Entry{}
	}
	if self == nil {
		self = []lan.Iface{}
	}
	s.Logf("%s pediu a lista: %d aparelhos%s", client, len(list), map[bool]string{true: " (rede varrida)", false: ""}[swept])
	writeJSON(w, http.StatusOK, Neighbors{
		ID: s.Info.ID, Name: s.Info.Name, Time: time.Now().UnixMilli(), Swept: swept, Self: self, Neighbors: list,
	})
}

// sweep acorda a tabela ARP, no máximo uma vez a cada SweepEvery (pedidos juntos esperam o mesmo).
func (s *Server) sweep(ctx context.Context, self []lan.Iface) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.lastSweep) < s.SweepEvery {
		return false
	}
	s.Src.Wake(ctx, self)
	s.lastSweep = time.Now()
	return true
}

// ServeDiscovery responde aos broadcasts "SKYSCAN?..." com o Info em JSON, até ctx acabar.
func (s *Server) ServeDiscovery(ctx context.Context, conn net.PacketConn) {
	go func() { <-ctx.Done(); _ = conn.Close() }()
	reply, _ := json.Marshal(s.Info)
	buf := make([]byte, 512)
	for {
		n, from, err := conn.ReadFrom(buf)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			continue
		}
		if !strings.HasPrefix(string(buf[:n]), DiscoverPrefix) || !isLocal(from.String()) {
			continue
		}
		_, _ = conn.WriteTo(reply, from)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func hostOf(remote string) string {
	if h, _, err := net.SplitHostPort(remote); err == nil {
		return h
	}
	return remote
}
