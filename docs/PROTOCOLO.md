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
a resposta diz se varreu (`swept`).

```json
{
  "id": "57277b8350ed32b5", "name": "LUKE", "time": 1796872417751, "swept": true,
  "self": [{"iface":"Ethernet","ip":"192.168.100.65","prefix":24,"mac":"08:60:6e:71:dc:cd"}],
  "neighbors": [{"ip":"192.168.100.1","mac":"6c:44:2a:d9:71:a6","iface":"192.168.100.65"}]
}
```

- `self`: as interfaces do próprio PC (o PC não aparece na própria tabela ARP).
- `neighbors`: só IPv4, sem broadcast/multicast; MAC minúsculo com `:`.
- `iface`: nome da interface (Linux/macOS) ou IP da interface (Windows).

## Segurança (limites conhecidos)

- HTTP sem TLS: na rede local, quem captura o tráfego vê o token e a lista de MACs.
  O que o token libera é só a leitura da tabela ARP, que qualquer PC da rede já consegue montar.
- O código de 6 dígitos cai depois de 5 erros, então adivinhar exige o usuário gerar códigos novos.
