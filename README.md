# SkyScan Agent

[![CI](https://github.com/dante-ernande/agent-skyscan/actions/workflows/ci.yml/badge.svg)](https://github.com/dante-ernande/agent-skyscan/actions/workflows/ci.yml)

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
   Os executáveis não são assinados:
   - **macOS**: o sistema recusa abrir um programa baixado de "desenvolvedor não identificado". Libere com
     `xattr -d com.apple.quarantine skyscan-agent-*` (ou em Ajustes › Privacidade e Segurança › Abrir Mesmo Assim).
   - **Windows**: se aparecer "O Windows protegeu o computador", clique em **Mais informações › Executar assim mesmo**.
   - **macOS com Firewall ligado**: na primeira vez o Mac pergunta se o `skyscan-agent` pode aceitar conexões de
     entrada: clique em **Permitir** (senão o celular não alcança o agente). Se a pergunta passou, libere em Ajustes ›
     Rede › Firewall › Opções.
   Confira o arquivo com o `SHA256SUMS.txt` da release, se quiser.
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

### Painel e ícone na bandeja / barra de menus

O agente tem um painel no navegador, que só abre no próprio PC: `skyscan-agent painel` (ou
http://127.0.0.1:47613/painel). Mostra o código para parear, os celulares pareados (com "Desparear"), os aparelhos
da rede com MAC, fabricante e há quanto tempo responderam, as redes do PC e as últimas mensagens.

No Windows, instalado (`skyscan-agent instalar`), o agente fica com um ícone na bandeja, perto do relógio: clique
para abrir o painel; botão direito para parear um celular, varrer a rede ou encerrar. Quando um celular pareia,
aparece uma notificação. O Windows 11 esconde ícones novos na setinha **^**: para deixá-lo sempre visível, arraste-o
para a barra ou ligue-o em Configurações › Personalização › Barra de tarefas › Outros ícones da bandeja.

No macOS, instalado, o ícone fica na barra de menus, no alto da tela, com o mesmo menu (sem ícone no Dock).
No Linux não há ícone: use `skyscan-agent painel`.

### Rodar sempre, sem terminal

```
skyscan-agent instalar
```

Copia o agente para a pasta do usuário e faz ele iniciar sozinho quando você entra no computador, sem janela
(Windows: chave "Executar" do usuário; macOS: LaunchAgent; Linux: serviço `systemd --user`). Não precisa de
administrador. Mostra um código para parear se ainda não houver celular pareado.

```
skyscan-agent painel       abre o painel no navegador
skyscan-agent parear       mostra um código para parear outro celular (com o agente rodando)
skyscan-agent status       diz se está instalado/rodando e quais celulares estão pareados
skyscan-agent desinstalar  para o segundo plano e apaga a cópia instalada (os pareamentos ficam)
skyscan-agent esquecer     desparea todos os celulares
skyscan-agent versao       mostra a versão
skyscan-agent -porta 47613 -nome "PC da sala"
```

No terminal, Enter gera um código novo e Ctrl+C sai. Em segundo plano, as mensagens vão para `agent.log`
na pasta de configuração (no macOS, `~/Library/Logs/skyscan-agent.log`).

Se instalou com outra porta (`instalar -porta 47614`), use a mesma opção nos outros comandos (`status -porta 47614`).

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

Go 1.23, só a biblioteca padrão. O ícone da barra de menus do macOS usa cgo (Cocoa): só existe quando o executável
é compilado num Mac (com as Command Line Tools); compilado em outro sistema, o agente do macOS funciona igual, sem o ícone.

```
go test ./...
go run . -dados ./tmp
.\build.ps1            # gera dist/ para Windows, macOS e Linux (amd64 e arm64)
bash scripts/smoke.sh <executável>   # instala, pareia, consulta e desinstala de verdade neste PC
```

O GitHub Actions (`.github/workflows/ci.yml`) roda `gofmt`, `go vet`, `go test` e o `smoke.sh` no Windows, Linux e
macOS a cada push. Para publicar uma versão: escreva a seção `## X.Y.Z` no `CHANGELOG.md`, troque a versão em
`main.go`/`build.ps1`, rode `python tools/gen_winres.py X.Y.Z` (versão do .exe) e envie a tag `vX.Y.Z`; o `release.yml` testa, gera os 6 executáveis com `SHA256SUMS.txt` e
publica a release com as notas do CHANGELOG.

```
main.go                 linha de comando, terminal, código de pareamento
internal/arp            leitura da tabela ARP e tempo desde a última resposta (parsers por sistema, testados)
internal/lan            interfaces do PC e "acordar" a tabela ARP
internal/pairing        código de 6 dígitos, tokens e config.json
internal/server         descoberta UDP, API HTTP e comandos locais
internal/service        instalar/desinstalar o segundo plano (Windows, macOS, Linux)
internal/localctl       a linha de comando falando com o agente que já está rodando
internal/server/panel   o painel (HTML/CSS/JS embutidos; só 127.0.0.1)
internal/tray           ícone na bandeja do Windows (API Win32 direto) e na barra de menus do macOS (Cocoa, cgo)
internal/assets         ícones e tabela de fabricantes por MAC (gerados por tools/gen_icons.py)
rsrc_windows_*.syso     ícone, versão e manifesto do .exe (tools/gen_winres.py <versão>, a cada versão nova)
scripts/                build.sh (release) e smoke.sh (teste de ponta a ponta)
```
