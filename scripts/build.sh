#!/usr/bin/env bash
# Gera o agente para Windows, macOS e Linux (amd64 e arm64) em dist/, com SHA256SUMS.txt.
# Mesmo resultado do build.ps1; usado pela release automática. Uso: scripts/build.sh 1.0.0
set -euo pipefail
VERSION=${1:?uso: scripts/build.sh <versão>}
cd "$(dirname "$0")/.."
rm -rf dist && mkdir dist
for target in windows/amd64 windows/arm64 darwin/amd64 darwin/arm64 linux/amd64 linux/arm64; do
  os=${target%/*}; arch=${target#*/}; ext=""
  [ "$os" = windows ] && ext=".exe"
  out="dist/skyscan-agent-$VERSION-$os-$arch$ext"
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o "$out" .
  echo "ok  $out"
done
(cd dist && sha256sum skyscan-agent-* > SHA256SUMS.txt)
