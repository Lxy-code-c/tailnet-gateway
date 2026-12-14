#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
: "${TS_AUTHKEY:?请先设置 TS_AUTHKEY（Tailscale 后台 Settings → Keys 生成）}"
: "${TNGATEWAY_TOKEN:?请先设置 TNGATEWAY_TOKEN（至少 16 个字符）}"
exec ./tngateway -config config.json
