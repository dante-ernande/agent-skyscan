#!/usr/bin/env bash
# Teste de ponta a ponta do executável de verdade, no sistema onde roda:
# instalar → status → parear (pela API, como o app) → consultar → desinstalar.
# Uso: scripts/smoke.sh <executável>. Deixa o sistema como estava (desinstala no fim, mesmo se falhar).
set -uo pipefail
BIN=${1:?uso: scripts/smoke.sh <executável>}
API=http://127.0.0.1:47613
DATA=$(mktemp -d)
WORK=$(mktemp -d)
step() { echo; echo "== $*"; }
fail() {
  echo "FALHOU: $*"
  "$BIN" desinstalar >/dev/null 2>&1
  exit 1
}

step versão
"$BIN" versao || fail "versao"

step instalar
"$BIN" instalar -nome "CI smoke" -dados "$DATA" | tee "$WORK/install.txt"
grep -q "Código de pareamento" "$WORK/install.txt" || fail "instalar não mostrou o código"

step status
"$BIN" status | tee "$WORK/status.txt"
grep -q "Instalado em segundo plano" "$WORK/status.txt" || fail "status: não instalado"
grep -q "Rodando: sim · CI smoke" "$WORK/status.txt" || fail "status: não está rodando com o nome dado"

step "parear pela API"
code=$("$BIN" parear | sed -nE 's/.*: ([0-9]{3}) ([0-9]{3}).*/\1\2/p')
[ ${#code} -eq 6 ] || fail "parear não mostrou o código"
curl -fsS "$API/v1/info" || fail "info"
echo
token=$(curl -fsS -X POST -d "{\"code\":\"$code\",\"client\":\"ci\"}" "$API/v1/pair" | sed -nE 's/.*"token":"([0-9a-f]{64})".*/\1/p')
[ -n "$token" ] || fail "pareamento"

step "consultar a tabela ARP"
curl -fsS -H "Authorization: Bearer $token" "$API/v1/neighbors?sweep=1" | tee "$WORK/neighbors.json"
echo
grep -q '"neighbors":' "$WORK/neighbors.json" || fail "resposta sem neighbors"
code401=$(curl -s -o /dev/null -w '%{http_code}' "$API/v1/neighbors")
[ "$code401" = 401 ] || fail "sem token devia dar 401, deu $code401"
"$BIN" status | grep -q "· ci (pareado" || fail "status sem o celular pareado"
[ -f "$DATA/config.json" ] || fail "config.json não foi para a pasta do -dados"

step "comando local recusado sem o cabeçalho"
code403=$(curl -s -o /dev/null -w '%{http_code}' -X POST "$API/v1/local/code")
[ "$code403" = 403 ] || fail "sem X-SkyScan-Local devia dar 403, deu $code403"

step "painel (só deste PC)"
curl -fsS "$API/painel" | grep -q "SkyScan Agent" || fail "painel não abriu"
curl -fsS -H "X-SkyScan-Local: 1" "$API/v1/local/neighbors" | grep -q '"devices":' || fail "painel sem aparelhos"
code_rebind=$(curl -s -o /dev/null -w '%{http_code}' -H "Host: ataque.exemplo" "$API/painel")
[ "$code_rebind" = 403 ] || fail "painel aceitou Host de fora (DNS rebinding): $code_rebind"
"$BIN" status | grep -q "Pareamentos em" || fail "status sem a pasta"

step "log do agente em segundo plano"
cat "$DATA/agent.log" 2>/dev/null | tail -5

step desinstalar
"$BIN" desinstalar | tee "$WORK/uninstall.txt"
grep -q "Desinstalado" "$WORK/uninstall.txt" || fail "desinstalar"
for _ in 1 2 3 4 5 6 7 8 9 10; do
  "$BIN" status | grep -q "Rodando: não" && break
  sleep 1
done
"$BIN" status | tee "$WORK/status.txt"
grep -q "Rodando: não" "$WORK/status.txt" || fail "continua rodando depois de desinstalar"
grep -q "Não instalado" "$WORK/status.txt" || fail "continua instalado"
echo; echo "OK"
