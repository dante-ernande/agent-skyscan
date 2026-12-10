// SkyScan Agent: roda num PC da rede e entrega ao app SkyScan o que o Android não deixa ver
// (MAC de cada aparelho, pela tabela ARP). Ver README.md e docs/PROTOCOLO.md.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"github.com/dante-ernande/agent-skyscan/internal/lan"
	"github.com/dante-ernande/agent-skyscan/internal/pairing"
	"github.com/dante-ernande/agent-skyscan/internal/server"
)

// version é trocada no build: -ldflags "-X main.version=0.2.0".
var version = "0.1.0"

func main() {
	enableUTF8Console()
	host, _ := os.Hostname()
	port := flag.Int("porta", server.Port, "porta TCP (API) e UDP (descoberta)")
	name := flag.String("nome", host, "nome do PC mostrado no app")
	data := flag.String("dados", defaultDataDir(), "pasta do config.json (pareamentos)")
	flag.Usage = usage
	flag.Parse()

	switch flag.Arg(0) {
	case "", "rodar":
		if err := run(*port, *name, *data); err != nil {
			fmt.Fprintln(os.Stderr, "Erro:", err)
			os.Exit(1)
		}
	case "esquecer":
		store, err := pairing.Open(*data)
		if err == nil {
			err = store.ForgetAll()
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "Erro:", err)
			os.Exit(1)
		}
		fmt.Println("Todos os celulares foram despareados.")
	case "versao", "version":
		fmt.Printf("SkyScan Agent %s (%s/%s)\n", version, runtime.GOOS, runtime.GOARCH)
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprint(flag.CommandLine.Output(), `SkyScan Agent: mostra ao app SkyScan o MAC dos aparelhos da rede.

Uso:
  skyscan-agent [opções]           roda o agente (Ctrl+C para sair)
  skyscan-agent esquecer           desparea todos os celulares
  skyscan-agent versao             mostra a versão

Opções:
`)
	flag.PrintDefaults()
}

func defaultDataDir() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "skyscan-agent")
}

func logf(format string, args ...any) {
	fmt.Printf("%s  %s\n", time.Now().Format("15:04:05"), fmt.Sprintf(format, args...))
}

func run(port int, name, dataDir string) error {
	store, err := pairing.Open(dataDir)
	if err != nil {
		return err
	}
	srv := &server.Server{
		Info: server.Info{
			App: "skyscan-agent", Protocol: server.Protocol, ID: store.ID(), Name: name,
			Version: version, OS: runtime.GOOS, Port: port,
		},
		Store:      store,
		Src:        server.SystemSource(),
		Logf:       logf,
		SweepEvery: 20 * time.Second,
	}

	addr := ":" + strconv.Itoa(port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("porta TCP %d ocupada? %w", port, err)
	}
	udp, err := net.ListenPacket("udp4", addr)
	if err != nil {
		_ = ln.Close()
		return fmt.Errorf("porta UDP %d ocupada? %w", port, err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	httpSrv := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 5 * time.Second}
	go srv.ServeDiscovery(ctx, udp)
	go func() {
		if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logf("Erro no servidor: %v", err)
			stop()
		}
	}()

	banner(srv.Info, store)
	go readKeys(ctx, store)

	<-ctx.Done()
	fmt.Println("\nEncerrando…")
	shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return httpSrv.Shutdown(shutdown)
}

func banner(info server.Info, store *pairing.Store) {
	fmt.Printf("SkyScan Agent %s · %s\n", info.Version, info.Name)
	ifs := lan.Local()
	if len(ifs) == 0 {
		fmt.Println("Atenção: nenhuma rede local encontrada (o PC está conectado ao Wi-Fi ou cabo?).")
	}
	for _, it := range ifs {
		fmt.Printf("Rede: %s · %s/%d\n", it.Name, it.IP, it.Prefix)
	}
	fmt.Printf("Ouvindo na porta %d (TCP e UDP).\n\n", info.Port)
	clients := store.Clients()
	if len(clients) == 0 {
		showCode(store)
	} else {
		fmt.Printf("%d celular(es) pareado(s). Aperte Enter para mostrar um código e parear outro.\n", len(clients))
	}
	fmt.Println("Ctrl+C para sair.")
	fmt.Println()
}

func showCode(store *pairing.Store) {
	code := store.NewCode()
	fmt.Printf("Código de pareamento: %s %s   (vale %d min)\n", code[:3], code[3:], int(pairing.CodeTTL.Minutes()))
	fmt.Println("No app: Ferramentas › Agente no PC › Parear.")
}

// readKeys: cada Enter gera um código novo. Sem terminal (ex.: rodando como serviço) só termina.
func readKeys(ctx context.Context, store *pairing.Store) {
	in := bufio.NewReader(os.Stdin)
	for ctx.Err() == nil {
		if _, err := in.ReadString('\n'); err != nil {
			return
		}
		showCode(store)
	}
}
