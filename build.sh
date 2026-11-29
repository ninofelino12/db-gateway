#!/usr/bin/env bash
set -euo pipefail

export PATH="/home/ninofelino12/go/go/bin:$PATH"

if ! command -v go >/dev/null 2>&1; then
  echo "Error: Go tidak ditemukan di PATH" >&2
  exit 1
fi

echo "Menjalankan go mod tidy..."
go mod tidy

echo "Membangun binary db-gateway..."
go build -o db-gateway ./cmd/gateway

echo "Build selesai: $(pwd)/db-gateway"
