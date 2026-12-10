package server

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dante-ernande/agent-skyscan/internal/arp"
	"github.com/dante-ernande/agent-skyscan/internal/lan"
	"github.com/dante-ernande/agent-skyscan/internal/pairing"
)

type fixture struct {
	srv   *Server
	h     http.Handler
	wakes int
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	store, err := pairing.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{}
	f.srv = &Server{
		Info:  Info{App: "skyscan-agent", Protocol: Protocol, ID: store.ID(), Name: "PC", Version: "test", OS: "test", Port: Port},
		Store: store,
		Src: Source{
			Local: func() []lan.Iface {
				return []lan.Iface{{Name: "eth0", IP: "192.168.1.5", Prefix: 24, MAC: "aa:bb:cc:00:00:05"}}
			},
			Read: func(context.Context) ([]arp.Entry, error) {
				return []arp.Entry{{IP: "192.168.1.1", MAC: "6c:44:2a:d9:71:a6", Iface: "eth0"}}, nil
			},
			Wake: func(context.Context, []lan.Iface) { f.wakes++ },
		},
		Logf:       func(string, ...any) {},
		SweepEvery: time.Minute,
	}
	f.h = f.srv.Handler()
	return f
}

func (f *fixture) do(method, path, body, token, remote string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.RemoteAddr = remote
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	return w
}

const phone = "192.168.1.40:51000"

func (f *fixture) pair(t *testing.T) string {
	t.Helper()
	code := f.srv.Store.NewCode()
	w := f.do("POST", "/v1/pair", `{"code":"`+code+`","client":"A52s"}`, "", phone)
	if w.Code != 200 {
		t.Fatalf("pair: %d %s", w.Code, w.Body)
	}
	var out struct{ Token, ID string }
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if out.Token == "" || out.ID != f.srv.Info.ID {
		t.Fatalf("resposta do pair: %s", w.Body)
	}
	return out.Token
}

func TestInfoIsPublicOnLan(t *testing.T) {
	f := newFixture(t)
	w := f.do("GET", "/v1/info", "", "", phone)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"app":"skyscan-agent"`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestRejectsPublicAddress(t *testing.T) {
	f := newFixture(t)
	if w := f.do("GET", "/v1/info", "", "", "8.8.8.8:1234"); w.Code != http.StatusForbidden {
		t.Fatalf("IP público aceito: %d", w.Code)
	}
}

func TestNeighborsNeedToken(t *testing.T) {
	f := newFixture(t)
	if w := f.do("GET", "/v1/neighbors", "", "", phone); w.Code != http.StatusUnauthorized {
		t.Fatalf("sem token: %d", w.Code)
	}
	if w := f.do("GET", "/v1/neighbors", "", "chute", phone); w.Code != http.StatusUnauthorized {
		t.Fatalf("token errado: %d", w.Code)
	}
}

func TestPairThenNeighbors(t *testing.T) {
	f := newFixture(t)
	token := f.pair(t)
	w := f.do("GET", "/v1/neighbors?sweep=1", "", token, phone)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var n Neighbors
	if err := json.Unmarshal(w.Body.Bytes(), &n); err != nil {
		t.Fatal(err)
	}
	if !n.Swept || len(n.Neighbors) != 1 || n.Neighbors[0].MAC != "6c:44:2a:d9:71:a6" || n.Self[0].MAC != "aa:bb:cc:00:00:05" {
		t.Fatalf("%+v", n)
	}
	// segundo pedido dentro de SweepEvery não varre de novo
	w = f.do("GET", "/v1/neighbors?sweep=1", "", token, phone)
	_ = json.Unmarshal(w.Body.Bytes(), &n)
	if n.Swept || f.wakes != 1 {
		t.Fatalf("varreu de novo: swept=%v wakes=%d", n.Swept, f.wakes)
	}
}

func TestBadCodeAndNoCode(t *testing.T) {
	f := newFixture(t)
	if w := f.do("POST", "/v1/pair", `{"code":"123456"}`, "", phone); w.Code != http.StatusConflict {
		t.Fatalf("sem código ativo: %d", w.Code)
	}
	code := f.srv.Store.NewCode()
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	w := f.do("POST", "/v1/pair", `{"code":"`+wrong+`"}`, "", phone)
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), `"left":4`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := f.do("POST", "/v1/pair", `nada`, "", phone); w.Code != http.StatusBadRequest {
		t.Fatalf("corpo inválido: %d", w.Code)
	}
}

func TestUnpair(t *testing.T) {
	f := newFixture(t)
	token := f.pair(t)
	if w := f.do("DELETE", "/v1/pair", "", token, phone); w.Code != http.StatusNoContent {
		t.Fatalf("%d", w.Code)
	}
	if w := f.do("GET", "/v1/neighbors", "", token, phone); w.Code != http.StatusUnauthorized {
		t.Fatalf("token esquecido ainda vale: %d", w.Code)
	}
}

func TestDiscovery(t *testing.T) {
	f := newFixture(t)
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go f.srv.ServeDiscovery(ctx, conn)

	client, _ := net.ListenPacket("udp4", "127.0.0.1:0")
	defer client.Close()
	_, _ = client.WriteTo([]byte("ignorar"), conn.LocalAddr())
	_, _ = client.WriteTo([]byte(DiscoverPrefix+"1"), conn.LocalAddr())
	_ = client.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 512)
	n, _, err := client.ReadFrom(buf)
	if err != nil {
		t.Fatal(err)
	}
	var info Info
	if err := json.Unmarshal(buf[:n], &info); err != nil || info.ID != f.srv.Info.ID || info.Protocol != Protocol {
		t.Fatalf("%s %v", buf[:n], err)
	}
}
