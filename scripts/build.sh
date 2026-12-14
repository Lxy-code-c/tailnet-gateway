#!/usr/bin/env bash
# 编译真实 Tailscale 上游二进制与本项目网关。需要 Go >= 1.27.4。
set -euo pipefail
cd "$(dirname "$0")/.."
export GOTOOLCHAIN=auto
export GOFLAGS=-mod=mod
export GOPROXY="${GOPROXY:-https://proxy.golang.org,direct}"
mkdir -p bin
go build -trimpath -ldflags "-s -w" -o bin/tailscaled tailscale.com/cmd/tailscaled
go build -trimpath -ldflags "-s -w" -o bin/tailscale  tailscale.com/cmd/tailscale
go build -trimpath -ldflags "-s -w" -o bin/tngateway  ./cmd/tngateway
echo "built:"; ls -lh bin
