# Mudanças

Cada versão tem uma seção `## X.Y.Z`; a release automática (tag `vX.Y.Z`) publica o texto dela.

## 1.2.0

- **Ícone na barra de menus do macOS**: o S do SkyScan no alto da tela (preto ou branco, conforme o tema), com o mesmo menu do Windows: Abrir painel, Parear um celular, Varrer a rede, Encerrar. Sem ícone no Dock. Notificação do macOS quando um celular pareia.
- Os executáveis do macOS agora são compilados num Mac (Intel e Apple Silicon, macOS 11 ou mais novo).
- macOS: "Encerrar o agente" vale até o próximo login (antes o launchd o ligava de novo na hora).
- Mensagens do log com a concordância certa ("a pedido da bandeja").

## 1.1.0

- **Painel no navegador** (`skyscan-agent painel`, só no próprio PC): código de pareamento, celulares pareados com "Desparear", aparelhos da rede com MAC, **fabricante** e há quanto tempo responderam, redes do PC e atividade recente. Claro ou escuro, como o sistema.
- **Ícone na bandeja do Windows**: clique abre o painel; menu com Parear um celular, Varrer a rede e Encerrar; notificação quando um celular pareia.
- O `.exe` do Windows tem ícone, nome e versão (aparece como "SkyScan Agent" nas notificações e no Gerenciador de Tarefas).
- Segurança: comandos locais e painel conferem também o cabeçalho `Host` (barra "DNS rebinding").
- README: Firewall do macOS (clique em Permitir na primeira vez).

## 1.0.0

- **Testado de verdade nos 3 sistemas**: a cada mudança, o GitHub Actions roda os testes e um teste de ponta a ponta do executável (instalar, parear pela API, consultar, desinstalar) no Windows, no Linux (systemd) e no macOS (launchd).
- `instalar -nome "PC da sala"` (e `-porta`, `-dados`) agora vale também para o segundo plano; antes essas opções eram ignoradas.
- `status` mostra onde ficam os pareamentos; `desinstalar` mostra o comando certo para apagá-los.
- A "última consulta" de cada celular sobrevive a reinícios do agente.
- A consulta (`/v1/neighbors`) informa a versão do agente: o app SkyScan avisa quando o agente do PC está desatualizado.
- Linux: lê o `ip -s neigh` dos kernels novos (que colam "probes" no número).
- Releases geradas pelo GitHub Actions a partir de uma tag, com `SHA256SUMS.txt`.

Protocolo continua na versão 1 (campos novos e opcionais): o app 1.0 e 1.1 seguem funcionando.

## 0.2.0

- **Roda sozinho em segundo plano**: `skyscan-agent instalar` copia o agente para a pasta do usuário e faz ele iniciar quando você entra no computador, sem janela e sem administrador (Windows: chave Executar; macOS: LaunchAgent; Linux: `systemd --user`).
- Novos comandos: `parear`, `status`, `desinstalar`.
- **Aparelhos escondidos**: cada vizinho vem com `seenMs` (há quanto tempo respondeu na rede). Com o app SkyScan 1.1.0, aparelhos que bloqueiam ping e TCP, mas que o PC viu há pouco, também entram no scan. Windows e Linux.
- O agente varre a rede ao iniciar e a cada minuto.

## 0.1.0

- Primeira versão: lê a tabela ARP do PC e entrega IP → MAC ao app SkyScan. Descoberta por broadcast UDP e API HTTP na porta 47613, só para IPs da rede local. Pareamento por código de 6 dígitos.
