// Package server responde ao app SkyScan: descoberta por UDP e API HTTP (ver docs/PROTOCOLO.md).
package server

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dante-ernande/agent-skyscan/internal/arp"
	"github.com/dante-ernande/agent-skyscan/internal/assets"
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
	Version   string      `json:"version,omitempty"`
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
	// Quit encerra o agente (comando "skyscan-agent desinstalar" falando com o agente em segundo plano).
	Quit func()
	// DataDir: pasta do config.json, mostrada pelo "status" e "desinstalar" (só para o próprio PC).
	DataDir string
	// Log guarda as últimas mensagens, mostradas no painel (pode ser nil).
	Log *LogBook
	// OnPair avisa quando um celular pareia (a bandeja mostra uma notificação). Pode ser nil.
	OnPair func(client string)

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
	mux.HandleFunc("POST /v1/local/code", s.local(s.localCode))
	mux.HandleFunc("GET /v1/local/status", s.local(s.localStatus))
	mux.HandleFunc("POST /v1/local/quit", s.local(s.localQuit))
	mux.HandleFunc("POST /v1/local/forget", s.local(s.localForget))
	mux.HandleFunc("POST /v1/local/unpair", s.local(s.localUnpair))
	mux.HandleFunc("GET /v1/local/neighbors", s.local(s.localNeighbors))
	mux.HandleFunc("GET /painel", s.page(s.panelFile))
	mux.HandleFunc("GET /painel/{file}", s.page(s.panelFile))
	mux.HandleFunc("GET /{$}", s.page(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/painel", http.StatusFound)
	}))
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
		if s.OnPair != nil {
			s.OnPair(strings.TrimSpace(body.Client))
		}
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
		ID: s.Info.ID, Name: s.Info.Name, Version: s.Info.Version, Time: time.Now().UnixMilli(), Swept: swept, Self: self, Neighbors: list,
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

// LocalHeader tem de vir nos comandos locais: um site aberto no navegador não consegue mandar esse
// cabeçalho para 127.0.0.1 sem uma pré-checagem de CORS, que o agente não aceita.
const LocalHeader = "X-SkyScan-Local"

// FromHeader diz quem pediu o comando local ("painel", "bandeja"); sem ele, é o terminal.
const FromHeader = "X-SkyScan-From"

// local aceita só pedidos do próprio PC (loopback) com [LocalHeader]: são os comandos
// "skyscan-agent parear/status/desinstalar" e o painel falando com o agente que roda em segundo plano.
func (s *Server) local(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !fromThisPC(r) || r.Header.Get(LocalHeader) != "1" {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "not_local"})
			return
		}
		next(w, r)
	}
}

// page serve o painel só para o próprio PC.
func (s *Server) page(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !fromThisPC(r) {
			http.Error(w, "O painel só abre no próprio PC: http://127.0.0.1:"+strconv.Itoa(s.Info.Port)+"/painel", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

// fromThisPC: conexão de loopback E endereço digitado de loopback. O segundo teste barra o "DNS rebinding"
// (um site que faz o próprio nome apontar para 127.0.0.1 continua mandando Host: site-do-ataque).
func fromThisPC(r *http.Request) bool {
	ap, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || !ap.Addr().Unmap().IsLoopback() {
		return false
	}
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	switch strings.ToLower(strings.Trim(host, "[]")) {
	case "127.0.0.1", "localhost", "::1":
		return true
	}
	return false
}

// by e from dizem quem pediu, com o artigo certo: "pelo terminal", "pela bandeja"; "do painel", "da bandeja".
func by(r *http.Request) string {
	switch r.Header.Get(FromHeader) {
	case "painel":
		return "pelo painel"
	case "bandeja":
		return "pela bandeja"
	}
	return "pelo terminal"
}

func from(r *http.Request) string {
	switch r.Header.Get(FromHeader) {
	case "painel":
		return "do painel"
	case "bandeja":
		return "da bandeja"
	}
	return "do terminal"
}

// LocalCode é a resposta de POST /v1/local/code.
type LocalCode struct {
	Code    string `json:"code"`
	Minutes int    `json:"minutes"`
}

func (s *Server) localCode(w http.ResponseWriter, r *http.Request) {
	code := s.Store.NewCode()
	s.Logf("Novo código de pareamento pedido %s", by(r))
	writeJSON(w, http.StatusOK, LocalCode{Code: code, Minutes: int(pairing.CodeTTL.Minutes())})
}

// LocalStatus é a resposta de GET /v1/local/status.
type LocalStatus struct {
	Info    Info             `json:"info"`
	Clients []pairing.Client `json:"clients"`
	DataDir string           `json:"dataDir,omitempty"`
	// Code: código de pareamento ativo (o painel o mostra de novo ao recarregar) e quando vence (ms).
	Code    string   `json:"code,omitempty"`
	CodeEnd int64    `json:"codeEnd,omitempty"`
	Log     []string `json:"log,omitempty"`
}

func (s *Server) localStatus(w http.ResponseWriter, _ *http.Request) {
	clients := s.Store.Clients()
	for i := range clients {
		clients[i].ID = pairing.ClientID(clients[i].TokenHash)
		clients[i].TokenHash = "" // não sai do agente
	}
	if clients == nil {
		clients = []pairing.Client{}
	}
	st := LocalStatus{Info: s.Info, Clients: clients, DataDir: s.DataDir}
	if code, end := s.Store.ActiveCode(); code != "" {
		st.Code, st.CodeEnd = code, end.UnixMilli()
	}
	if s.Log != nil {
		st.Log = s.Log.Lines()
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) localQuit(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNoContent)
	if s.Quit != nil {
		s.Logf("Encerrando a pedido %s", from(r))
		go s.Quit()
	}
}

func (s *Server) localForget(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.ForgetAll(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "internal"})
		return
	}
	s.Logf("Todos os celulares foram despareados %s", by(r))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) localUnpair(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad_request"})
		return
	}
	name, err := s.Store.ForgetID(body.ID)
	if errors.Is(err, pairing.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "not_found"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "internal"})
		return
	}
	s.Logf("Despareado %s: %s", by(r), name)
	w.WriteHeader(http.StatusNoContent)
}

// LocalDevice é um vizinho com o fabricante (para o painel).
type LocalDevice struct {
	arp.Entry
	Vendor string `json:"vendor,omitempty"`
}

// LocalNeighbors é a resposta de GET /v1/local/neighbors.
type LocalNeighbors struct {
	Time    int64         `json:"time"`
	Swept   bool          `json:"swept"`
	Self    []lan.Iface   `json:"self"`
	Devices []LocalDevice `json:"devices"`
}

func (s *Server) localNeighbors(w http.ResponseWriter, r *http.Request) {
	self := s.Src.Local()
	swept := r.URL.Query().Get("sweep") == "1" && s.sweep(r.Context(), self)
	list, err := s.Src.Read(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "arp_failed"})
		return
	}
	out := LocalNeighbors{Time: time.Now().UnixMilli(), Swept: swept, Self: self, Devices: make([]LocalDevice, 0, len(list))}
	if out.Self == nil {
		out.Self = []lan.Iface{}
	}
	for _, e := range list {
		out.Devices = append(out.Devices, LocalDevice{Entry: e, Vendor: assets.Vendor(e.MAC)})
	}
	writeJSON(w, http.StatusOK, out)
}

// KeepFresh acorda a tabela ARP ao iniciar e a cada [every] até ctx acabar, para o tempo desde a última
// resposta de cada vizinho (seenMs) ficar atual entre um scan do app e outro. O sistema só pergunta de novo
// a um vizinho quando a entrada fica velha (~45 s no Windows) e recebe tráfego: com [every] = 1 min, quem está
// na rede fica sempre abaixo de ~70 s, e quem saiu só aumenta.
func (s *Server) KeepFresh(ctx context.Context, every time.Duration) {
	s.sweep(ctx, s.Src.Local())
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.sweep(ctx, s.Src.Local())
		}
	}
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
