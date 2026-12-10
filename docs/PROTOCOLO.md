# Protocolo SkyScan Agent · versão 1

O app fala com o agente só pela rede local. A mesma porta (padrão **47613**) é usada em TCP (API HTTP) e UDP (descoberta).
O agente recusa qualquer pedido vindo de IP que não seja privado (10/8, 172.16/12, 192.168/16), link-local ou loopback.

## Descoberta (UDP)

O app manda um datagrama que começa com `SKYSCAN?` (ex.: `SKYSCAN?1`) para o broadcast da rede, porta 47613.
Cada agente responde ao remetente com o `Info` em JSON:

```json
{"app":"skyscan-agent","v":1,"id":"57277b8350ed32b5","name":"LUKE","version":"0.1.0","os":"windows","port":47613}
```

- `v`: versão do protocolo. O app ignora agentes com `v` maior do que conhece.
- `id`: fixo por instalação do agente (o app reconhece o mesmo PC mesmo se o IP mudar).
- `port`: porta TCP da API.

## API HTTP

Respostas em JSON (UTF-8). Erros: `{"error":"<código>"}`. Corpo máximo de 4 KB.

| Método e caminho | Autenticação | O quê |
|---|---|---|
| `GET /v1/info` | não | o mesmo `Info` da descoberta |
| `POST /v1/pair` | não | troca o código de 6 dígitos por um token |
| `DELETE /v1/pair` | sim | esquece o celular dono do token (204) |
| `GET /v1/neighbors[?sweep=1]` | sim | tabela ARP do PC |

Autenticação: cabeçalho `Authorization: Bearer <token>`. Sem token válido: 401 `unauthorized`.

### POST /v1/pair

Pedido: `{"code":"579105","client":"Galaxy A52s"}`

| Status | Corpo | Significado |
|---|---|---|
| 200 | `{"token":"<64 hex>","id":"…","name":"LUKE"}` | pareado; o app guarda o token |
| 403 | `{"error":"bad_code","left":4}` | código errado; restam `left` tentativas |
| 429 | `{"error":"locked"}` | 5 erros: código cancelado (Enter no PC gera outro) |
| 409 | `{"error":"no_code"}` | nenhum código ativo (vencido, já usado ou cancelado) |
| 400 | `{"error":"bad_request"}` | JSON inválido |

O código vale 10 minutos e serve para um pareamento só. O agente guarda apenas o SHA-256 do token.

### GET /v1/neighbors

`sweep=1` pede ao agente que "acorde" a tabela ARP antes de ler: manda 1 byte UDP para cada IP das suas
sub-redes (até /22; redes maiores só no /24 do próprio IP) e espera 1,5 s. Acontece no máximo uma vez a cada 20 s;
a resposta diz se varreu (`swept`). Além disso, o agente varre sozinho ao iniciar e a cada minuto, para manter
`seenMs` atual entre um scan e outro.

```json
{
  "id": "57277b8350ed32b5", "name": "LUKE", "version": "1.0.0", "time": 1796872417751, "swept": true,
  "self": [{"iface":"Ethernet","ip":"192.168.100.65","prefix":24,"mac":"08:60:6e:71:dc:cd"}],
  "neighbors": [{"ip":"192.168.100.1","mac":"6c:44:2a:d9:71:a6","iface":"Ethernet","seenMs":2000}]
}
```

- `version` (agente 1.0+, opcional): versão do agente, para o app saber quando ele foi atualizado sem parear de novo.
- `self`: as interfaces do próprio PC (o PC não aparece na própria tabela ARP).
- `neighbors`: só IPv4, sem broadcast/multicast; MAC minúsculo com `:`.
- `iface`: nome da interface (no Windows, IP da interface quando a leitura cai no `arp -a`).
- `seenMs` (agente 0.2+, opcional): ms desde que o vizinho confirmou estar na rede (resposta ARP). Windows
  (`GetIpNetTable2`) e Linux (`ip -s neigh`); ausente no macOS e quando o sistema não informa. O sistema reconfirma
  um vizinho ~45 s depois da última resposta, se houver tráfego: com a varredura de minuto em minuto, quem está na
  rede fica abaixo de ~70 s. O app conta como online quem tem `seenMs` ≤ 150 000, mesmo sem responder ao scan.
  Campo novo e opcional: o protocolo continua na versão 1.

### Comandos locais (só do próprio PC)

Usados pela linha de comando (`parear`, `status`, `esquecer`, `instalar`) para falar com o agente que já está rodando.
Só aceitos de `127.0.0.1`/`::1`, com o cabeçalho `Host` também de loopback (`127.0.0.1`, `localhost`, `[::1]`;
barra o "DNS rebinding") e com o cabeçalho `X-SkyScan-Local: 1` (um site aberto no navegador não consegue mandar
esse cabeçalho sem permissão). Fora disso: 403. `X-SkyScan-From: painel|bandeja` só muda o texto do log.

| Método e caminho | O quê |
|---|---|
| `POST /v1/local/code` | gera um código de pareamento: `{"code":"579105","minutes":10}` |
| `GET /v1/local/status` | `{"info":{…},"clients":[{"name":"…","paired":"…","lastSeen":"…"}]}` (sem hashes) |
| `POST /v1/local/forget` | desparea todos os celulares (204) |
| `POST /v1/local/quit` | encerra o agente (204) |
| `POST /v1/local/unpair` | `{"id":"<12 hex>"}` desparea um celular (o `id` vem do status); 204, 404 se não existe |
| `GET /v1/local/neighbors[?sweep=1]` | `{"time","swept","self":[…],"devices":[{"ip","mac","iface","seenMs","vendor"}]}` |

O status também traz `code`/`codeEnd` (código de pareamento ativo) e `log` (últimas mensagens).

### Painel

`GET /painel` (e `/painel/app.js`, `/painel/app.css`, `/painel/icon.png`; `/` redireciona) serve o painel, com as
mesmas regras de loopback e `Host`, e `Content-Security-Policy` que só deixa a página falar com o próprio agente.

## Segurança (limites conhecidos)

- HTTP sem TLS: na rede local, quem captura o tráfego vê o token e a lista de MACs.
  O que o token libera é só a leitura da tabela ARP, que qualquer PC da rede já consegue montar.
- O código de 6 dígitos cai depois de 5 erros, então adivinhar exige o usuário gerar códigos novos.
