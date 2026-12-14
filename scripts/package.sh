#!/usr/bin/env bash
# 交叉编译并打包各平台发布件到 dist/
set -euo pipefail
cd "$(dirname "$0")/.."
export GOTOOLCHAIN=auto GOFLAGS=-mod=mod
VERSION="${VERSION:-v0.1.0}"
mkdir -p dist
for target in linux/amd64 linux/arm64 windows/amd64 darwin/amd64 darwin/arm64; do
  os=${target%/*}; arch=${target#*/}
  out="dist/tailnet-gateway_${VERSION}_${os}_${arch}"
  mkdir -p "$out"
  ext=""; [ "$os" = windows ] && ext=".exe"
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "-s -w -X tailscale.com/version.longStamp=1.106.5-tngw -X tailscale.com/version.shortStamp=1.106.5" -o "$out/tailscaled$ext" tailscale.com/cmd/tailscaled
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "-s -w -X tailscale.com/version.longStamp=1.106.5-tngw -X tailscale.com/version.shortStamp=1.106.5" -o "$out/tailscale$ext" tailscale.com/cmd/tailscale
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "-s -w -X tailscale.com/version.longStamp=1.106.5-tngw -X tailscale.com/version.shortStamp=1.106.5" -o "$out/tngateway$ext" ./cmd/tngateway
  cp config.example.json README.md LICENSE "$out/"
  [ "$os" = windows ] && cp scripts/run-windows.ps1 "$out/" || cp scripts/run.sh "$out/"
  (cd dist && zip -qr "$(basename "$out").zip" "$(basename "$out")")
done
sha256sum dist/*.zip > dist/SHA256SUMS
ls -lh dist
