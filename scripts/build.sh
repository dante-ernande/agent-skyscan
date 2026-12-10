#!/usr/bin/env bash
# Gera o agente em dist/, com SHA256SUMS.txt. Uso: scripts/build.sh 1.2.0
# TARGETS escolhe os sistemas (padrão: os 6). Os do macOS só têm o ícone na barra de menus se compilados num Mac
# (precisam de cgo/Cocoa): a release compila Windows/Linux no Linux e o macOS num Mac do GitHub.
set -euo pipefail
VERSION=${1:?uso: scripts/build.sh <versão>}
TARGETS=${TARGETS:-"windows/amd64 windows/arm64 darwin/amd64 darwin/arm64 linux/amd64 linux/arm64"}
cd "$(dirname "$0")/.."
mkdir -p dist
for target in $TARGETS; do
  os=${target%/*}; arch=${target#*/}; ext=""
  [ "$os" = windows ] && ext=".exe"
  out="dist/skyscan-agent-$VERSION-$os-$arch$ext"
  cgo=0; cc=${CC:-cc}
  if [ "$os" = darwin ]; then
    if [ "$(uname -s)" = Darwin ]; then
      cgo=1
      cc="clang -arch $([ "$arch" = amd64 ] && echo x86_64 || echo arm64)"
    else
      echo "aviso: $out sem ícone na barra de menus (compile num Mac para ter)"
    fi
  fi
  CGO_ENABLED=$cgo CC="$cc" MACOSX_DEPLOYMENT_TARGET=11.0 GOOS=$os GOARCH=$arch \
    go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o "$out" .
  echo "ok  $out"
done
cd dist
if command -v sha256sum >/dev/null; then sha256sum skyscan-agent-* > SHA256SUMS.txt; else shasum -a 256 skyscan-agent-* > SHA256SUMS.txt; fi
