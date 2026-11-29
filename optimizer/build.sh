#!/usr/bin/env bash
# Builds release binaries for Windows, macOS and Linux into dist/.
set -euo pipefail
cd "$(dirname "$0")"
VERSION="${1:-dev}"
cp ../launcher/Ev.apk assets/Ev.apk
rm -rf dist && mkdir -p dist
for t in windows/amd64 windows/arm64 linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do
  os=${t%/*}; arch=${t#*/}; ext=""; [ "$os" = windows ] && ext=".exe"
  out="dist/projection-optimizer-${VERSION}-${os}-${arch}${ext}"
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o "$out" .
  echo "built $out"
done
(cd dist && sha256sum * > SHA256SUMS.txt)
