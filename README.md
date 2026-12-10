# SkyScan Agent

Programa pequeno para Windows, macOS e Linux que roda num PC da sua rede e mostra ao app
**SkyScan** (Android) o **MAC de cada aparelho**.

Desde o Android 10, apps não podem ler a tabela ARP, então o celular não vê o MAC nem o fabricante
dos outros aparelhos. Um PC na mesma rede vê. O agente lê a tabela ARP do PC e entrega ao app,
que passa a mostrar o fabricante e a reconhecer melhor cada aparelho entre um scan e outro.

## Como usar

1. Baixe o executável do seu sistema na página de
   [releases](https://github.com/dante-ernande/agent-skyscan/releases) (ou gere com `.\build.ps1`, pasta `dist/`).
   Com Go instalado também dá: `go install github.com/dante-ernande/agent-skyscan@latest` (o comando fica `agent-skyscan`).
   No macOS e no Linux, dê permissão de execução: `chmod +x skyscan-agent-*`.
2. Rode no terminal:
   ```
   skyscan-agent
   ```
   No Windows, na primeira vez, o Firewall pergunta se libera o acesso: marque **Redes privadas**.
   A rede de casa também precisa estar como **Privada** (Configurações › Rede e Internet › sua conexão ›
   Tipo de perfil de rede). Numa rede "Pública" o Windows bloqueia o celular mesmo com o agente liberado.
3. O agente mostra um código de 6 dígitos. No app: **Ferramentas › Agente no PC › Procurar na rede** e digite o código.
4. Pronto. Cada scan do app pergunta ao agente os MACs. Aparelhos que não respondem ao scan do celular
   (bloqueiam ping e TCP), mas que o PC viu na rede há pouco, também entram na lista (Windows e Linux).

### Rodar sempre, sem terminal

```
skyscan-agent instalar
```

Copia o agente para a pasta do usuário e faz ele iniciar sozinho quando você entra no computador, sem janela
(Windows: chave "Executar" do usuário; macOS: LaunchAgent; Linux: serviço `systemd --user`). Não precisa de
administrador. Mostra um código para parear se ainda não houver celular pareado.

```
skyscan-agent parear       mostra um código para parear outro celular (com o agente rodando)
skyscan-agent status       diz se está instalado/rodando e quais celulares estão pareados
skyscan-agent desinstalar  para o segundo plano e apaga a cópia instalada (os pareamentos ficam)
skyscan-agent esquecer     desparea todos os celulares
skyscan-agent versao       mostra a versão
skyscan-agent -porta 47613 -nome "PC da sala"
```

No terminal, Enter gera um código novo e Ctrl+C sai. Em segundo plano, as mensagens vão para `agent.log`
na pasta de configuração (no macOS, `~/Library/Logs/skyscan-agent.log`).

No Linux, para o serviço iniciar antes do login (num servidor sem tela): `loginctl enable-linger $USER`.

Os pareamentos ficam em `config.json`, na pasta de configuração do usuário
(`%AppData%\skyscan-agent` no Windows, `~/Library/Application Support/skyscan-agent` no macOS,
`~/.config/skyscan-agent` no Linux). Só o hash dos tokens é guardado.

## Privacidade e segurança

- Só responde a IPs da rede local (privados). Nada sai para a internet.
- Sem pareamento, o agente só informa o próprio nome e versão.
- Não precisa de administrador: para encher a tabela ARP ele manda 1 byte UDP para cada IP da sub-rede.

Detalhes do protocolo em [docs/PROTOCOLO.md](docs/PROTOCOLO.md).

## Desenvolvimento

Go 1.23, só a biblioteca padrão.

```
go test ./...
go run . -dados ./tmp
.\build.ps1            # gera dist/ para Windows, macOS e Linux (amd64 e arm64)
```

```
main.go                 linha de comando, terminal, código de pareamento
internal/arp            leitura da tabela ARP e tempo desde a última resposta (parsers por sistema, testados)
internal/lan            interfaces do PC e "acordar" a tabela ARP
internal/pairing        código de 6 dígitos, tokens e config.json
internal/server         descoberta UDP, API HTTP e comandos locais
internal/service        instalar/desinstalar o segundo plano (Windows, macOS, Linux)
internal/localctl       a linha de comando falando com o agente que já está rodando
```
