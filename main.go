// SkyScan Agent: roda num PC da rede e entrega ao app SkyScan o que o Android não deixa ver
// (MAC de cada aparelho, pela tabela ARP). Ver README.md e docs/PROTOCOLO.md.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/dante-ernande/agent-skyscan/internal/browser"
	"github.com/dante-ernande/agent-skyscan/internal/lan"
	"github.com/dante-ernande/agent-skyscan/internal/localctl"
	"github.com/dante-ernande/agent-skyscan/internal/pairing"
	"github.com/dante-ernande/agent-skyscan/internal/server"
	"github.com/dante-ernande/agent-skyscan/internal/service"
	"github.com/dante-ernande/agent-skyscan/internal/tray"
)

// version é trocada no build: -ldflags "-X main.version=1.2.0".
var version = "1.2.0"

// out recebe as mensagens: o terminal, ou o arquivo agent.log em segundo plano.
var out io.Writer = os.Stdout

// recent guarda as últimas mensagens para o painel.
var recent = &server.LogBook{}

type options struct {
	port  int
	name  string
	data  string
	fundo bool
	// extra: as opções digitadas (-porta, -nome, -dados), que o "instalar" grava no segundo plano.
	extra []string
}

func main() {
	enableUTF8Console()
	args := os.Args[1:]
	cmd := "rodar"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	host, _ := os.Hostname()
	var o options
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	fs.IntVar(&o.port, "porta", server.Port, "porta TCP (API) e UDP (descoberta)")
	fs.StringVar(&o.name, "nome", host, "nome do PC mostrado no app")
	fs.StringVar(&o.data, "dados", defaultDataDir(), "pasta do config.json (pareamentos)")
	fs.BoolVar(&o.fundo, "fundo", false, "segundo plano: sem terminal, mensagens em agent.log")
	fs.Usage = usage
	_ = fs.Parse(args)
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "porta", "nome":
			o.extra = append(o.extra, "-"+f.Name, f.Value.String())
		case "dados":
			if abs, err := filepath.Abs(o.data); err == nil {
				o.data = abs
			}
			o.extra = append(o.extra, "-dados", o.data)
		}
	})

	var err error
	switch cmd {
	case "rodar":
		err = run(o)
	case "instalar":
		err = install(o)
	case "desinstalar":
		err = uninstall(o)
	case "parear":
		err = pairCode(o)
	case "status":
		err = status(o)
	case "painel":
		err = openPanel(o)
	case "esquecer":
		err = forget(o)
	case "versao", "version":
		fmt.Printf("SkyScan Agent %s (%s/%s)\n", version, runtime.GOOS, runtime.GOARCH)
	case "ajuda", "help":
		usage()
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Erro:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Print(`SkyScan Agent: mostra ao app SkyScan o MAC dos aparelhos da rede.

Uso:
  skyscan-agent                 roda no terminal (Ctrl+C para sair)
  skyscan-agent instalar        roda sozinho em segundo plano, inclusive depois de reiniciar o PC
  skyscan-agent painel          abre o painel no navegador (celulares, aparelhos da rede, código)
  skyscan-agent parear          mostra um código para parear um celular (com o agente rodando)
  skyscan-agent status          diz se está rodando e quais celulares estão pareados
  skyscan-agent desinstalar     para o segundo plano e apaga a cópia instalada
  skyscan-agent esquecer        desparea todos os celulares
  skyscan-agent versao          mostra a versão

Opções (antes ou depois do comando):
  -porta 47613                  porta TCP (API) e UDP (descoberta)
  -nome "PC da sala"            nome do PC mostrado no app
  -dados <pasta>                onde ficam os pareamentos (config.json)
`)
}

func defaultDataDir() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "skyscan-agent")
}

func logf(format string, args ...any) {
	line := fmt.Sprintf("%s  %s", time.Now().Format("02/01 15:04:05"), fmt.Sprintf(format, args...))
	recent.Add(line)
	fmt.Fprintln(out, line)
}

func panelURL(port int) string { return fmt.Sprintf("http://127.0.0.1:%d/painel", port) }

// openLog abre agent.log na pasta de dados (recomeça se passar de 1 MB).
func openLog(dir string) io.Writer {
	_ = os.MkdirAll(dir, 0o700)
	path := filepath.Join(dir, "agent.log")
	if st, err := os.Stat(path); err == nil && st.Size() > 1<<20 {
		_ = os.Remove(path)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return io.Discard
	}
	return f
}

func run(o options) error {
	if o.fundo {
		out = openLog(o.data)
	}
	store, err := pairing.Open(o.data)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv := &server.Server{
		Info: server.Info{
			App: "skyscan-agent", Protocol: server.Protocol, ID: store.ID(), Name: o.name,
			Version: version, OS: runtime.GOOS, Port: o.port,
		},
		Store:      store,
		Src:        server.SystemSource(),
		Logf:       logf,
		SweepEvery: 20 * time.Second,
		Quit:       stop,
		DataDir:    o.data,
		Log:        recent,
	}

	addr := ":" + strconv.Itoa(o.port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		if localctl.Running(o.port) {
			if o.fundo {
				logf("Outro agente já está rodando na porta %d; este sai.", o.port)
				return nil
			}
			return fmt.Errorf("o agente já está rodando neste PC (talvez em segundo plano). Para parear um celular: skyscan-agent parear")
		}
		return fmt.Errorf("porta TCP %d ocupada? %w", o.port, err)
	}
	udp, err := net.ListenPacket("udp4", addr)
	if err != nil {
		_ = ln.Close()
		return fmt.Errorf("porta UDP %d ocupada? %w", o.port, err)
	}

	httpSrv := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 5 * time.Second}
	go srv.ServeDiscovery(ctx, udp)
	go srv.KeepFresh(ctx, time.Minute)
	go func() {
		if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logf("Erro no servidor: %v", err)
			stop()
		}
	}()

	if o.fundo {
		logf("SkyScan Agent %s em segundo plano · %s · porta %d", version, o.name, o.port)
		if tray.Supported() {
			srv.OnPair = func(client string) {
				tray.Notify("Celular pareado", client+" agora recebe os MACs deste PC.")
			}
		}
	} else {
		banner(srv.Info, store)
		go readKeys(ctx, store)
	}

	// O ícone (bandeja do Windows, barra de menus do macOS) roda aqui, na goroutine principal: o Cocoa exige.
	if o.fundo && tray.Supported() {
		if err := tray.Run(ctx, trayConfig(o, store, stop)); err != nil {
			logf("Ícone: %v", err)
		}
	}
	<-ctx.Done()
	logf("Encerrando…")
	_ = store.Flush()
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
	fmt.Printf("Ouvindo na porta %d (TCP e UDP).\n", info.Port)
	fmt.Printf("Painel (só neste PC): %s\n\n", panelURL(info.Port))
	if clients := store.Clients(); len(clients) == 0 {
		showCode(store.NewCode(), int(pairing.CodeTTL.Minutes()))
	} else {
		fmt.Printf("%d celular(es) pareado(s). Aperte Enter para mostrar um código e parear outro.\n", len(clients))
	}
	fmt.Println("Ctrl+C para sair. Para rodar sempre, sem terminal: skyscan-agent instalar")
	fmt.Println()
}

func showCode(code string, minutes int) {
	fmt.Printf("Código de pareamento: %s %s   (vale %d min)\n", code[:3], code[3:], minutes)
	fmt.Println("No app: Ferramentas › Agente no PC › Procurar na rede.")
}

// readKeys: cada Enter gera um código novo. Sem terminal só termina.
func readKeys(ctx context.Context, store *pairing.Store) {
	in := bufio.NewReader(os.Stdin)
	for ctx.Err() == nil {
		if _, err := in.ReadString('\n'); err != nil {
			return
		}
		showCode(store.NewCode(), int(pairing.CodeTTL.Minutes()))
	}
}

// trayConfig monta o ícone da bandeja (Windows): dica, menu e clique abrindo o painel.
func trayConfig(o options, store *pairing.Store, stop func()) tray.Config {
	open := func(hash string) func() {
		return func() {
			if err := browser.Open(panelURL(o.port) + hash); err != nil {
				logf("Não consegui abrir o navegador: %v", err)
			}
		}
	}
	phones := func() string {
		switch n := len(store.Clients()); n {
		case 0:
			return "nenhum celular pareado"
		case 1:
			return "1 celular pareado"
		default:
			return fmt.Sprintf("%d celulares pareados", n)
		}
	}
	return tray.Config{
		Tooltip: func() string { return "SkyScan Agent · " + o.name + "\n" + phones() },
		OnClick: open(""),
		Menu: func() []tray.Item {
			return []tray.Item{
				{Label: "SkyScan Agent " + version + " · " + o.name, Disabled: true},
				{Label: phones(), Disabled: true},
				{},
				{Label: "Abrir painel", Default: true, Action: open("")},
				{Label: "Parear um celular…", Action: open("#parear")},
				{Label: "Varrer a rede agora", Action: open("#varrer")},
				{},
				{Label: "Encerrar o agente", Action: func() { logf("Encerrando a pedido da bandeja"); stop() }},
			}
		},
	}
}

func openPanel(o options) error {
	if !localctl.Running(o.port) {
		return errors.New("o agente não está rodando. Rode \"skyscan-agent\" (no terminal) ou \"skyscan-agent instalar\"")
	}
	url := panelURL(o.port)
	fmt.Println("Painel:", url)
	return browser.Open(url)
}

func selfPath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return exe, nil
}

func install(o options) error {
	self, err := selfPath()
	if err != nil {
		return err
	}
	if localctl.Running(o.port) {
		fmt.Println("Encerrando o agente que está rodando para instalar esta versão…")
		if err := localctl.Quit(o.port, 6*time.Second); err != nil {
			return err
		}
	}
	p, err := service.Install(self, o.extra)
	if err != nil {
		return err
	}
	fmt.Printf("Instalado em %s\n", p.Exe)
	fmt.Println("O agente agora roda em segundo plano e inicia sozinho quando você entra no computador.")
	switch runtime.GOOS {
	case "windows":
		fmt.Println("O ícone do SkyScan fica na bandeja, perto do relógio (talvez escondido na setinha ^).")
		fmt.Println("Se o Firewall do Windows perguntar, marque Redes privadas e clique em Permitir.")
	case "darwin":
		if tray.Supported() {
			fmt.Println("O ícone do SkyScan fica na barra de menus, no alto da tela.")
		}
		fmt.Println("Se o macOS perguntar se o skyscan-agent pode aceitar conexões de entrada, clique em Permitir.")
	}
	fmt.Println("Painel (só neste PC):", panelURL(o.port), " · ou: skyscan-agent painel")
	if !localctl.WaitRunning(o.port, 10*time.Second) {
		fmt.Println("Atenção: o agente ainda não respondeu. Confira com: skyscan-agent status")
		return nil
	}
	st, err := localctl.Status(o.port)
	if err == nil && len(st.Clients) > 0 {
		fmt.Printf("%d celular(es) continuam pareados. Para parear outro: skyscan-agent parear\n", len(st.Clients))
		return nil
	}
	fmt.Println()
	return pairCode(o)
}

func uninstall(o options) error {
	if !service.IsInstalled() {
		fmt.Println("O agente não está instalado em segundo plano; nada a fazer.")
		return nil
	}
	dataDir := o.data
	if st, err := localctl.Status(o.port); err == nil && st.DataDir != "" {
		dataDir = st.DataDir
	}
	if err := service.Uninstall(); err != nil {
		return err
	}
	if localctl.Running(o.port) {
		_ = localctl.Quit(o.port, 6*time.Second)
	}
	var err error
	for i := 0; i < 10; i++ { // no Windows o .exe fica preso até o processo sair de vez
		if err = service.RemoveFiles(); err == nil {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	if err != nil {
		fmt.Printf("Não consegui apagar %s (%v); pode apagar à mão.\n", service.Paths().Exe, err)
	}
	fmt.Println("Desinstalado: o agente não roda mais em segundo plano.")
	forgetCmd := "skyscan-agent esquecer"
	if dataDir != defaultDataDir() {
		forgetCmd += ` -dados "` + dataDir + `"`
	}
	fmt.Printf("Os pareamentos continuam em %s (para apagar: %s).\n", dataDir, forgetCmd)
	return nil
}

func pairCode(o options) error {
	c, err := localctl.Code(o.port)
	if errors.Is(err, localctl.ErrNotRunning) {
		return errors.New("o agente não está rodando. Rode \"skyscan-agent\" (no terminal) ou \"skyscan-agent instalar\"")
	}
	if err != nil {
		return err
	}
	showCode(c.Code, c.Minutes)
	return nil
}

func status(o options) error {
	fmt.Printf("SkyScan Agent %s\n", version)
	if service.IsInstalled() {
		fmt.Printf("Instalado em segundo plano: %s\n", service.Paths().Exe)
	} else {
		fmt.Println("Não instalado em segundo plano (para instalar: skyscan-agent instalar).")
	}
	st, err := localctl.Status(o.port)
	if err != nil {
		fmt.Printf("Rodando: não (nada respondeu na porta %d).\n", o.port)
		return nil
	}
	fmt.Printf("Rodando: sim · %s · versão %s · porta %d\n", st.Info.Name, st.Info.Version, st.Info.Port)
	if st.DataDir != "" {
		fmt.Printf("Pareamentos em %s\n", st.DataDir)
	}
	if len(st.Clients) == 0 {
		fmt.Println("Nenhum celular pareado. Para parear: skyscan-agent parear")
	}
	for _, c := range st.Clients {
		seen := "nunca consultou"
		if !c.LastSeen.IsZero() {
			seen = "última consulta " + c.LastSeen.Format("02/01 15:04")
		}
		fmt.Printf("  · %s (pareado em %s, %s)\n", c.Name, c.Paired.Format("02/01/2006"), seen)
	}
	return nil
}

func forget(o options) error {
	if err := localctl.Forget(o.port); err == nil {
		fmt.Println("Todos os celulares foram despareados.")
		return nil
	} else if !errors.Is(err, localctl.ErrNotRunning) {
		return err
	}
	store, err := pairing.Open(o.data)
	if err == nil {
		err = store.ForgetAll()
	}
	if err != nil {
		return err
	}
	fmt.Println("Todos os celulares foram despareados.")
	return nil
}
