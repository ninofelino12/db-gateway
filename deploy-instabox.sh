#!/usr/bin/env bash
set -euo pipefail

BOX_NAME="dbgateway"
PORT="8080"

echo "==> 1. Memeriksa / Membuat instabox sandbox ($BOX_NAME)..."
if instabox get "$BOX_NAME" >/dev/null 2>&1; then
  echo "Sandbox $BOX_NAME sudah ada."
else
  instabox create --name "$BOX_NAME" --meta repo="db-gateway"
fi

echo "==> 2. Mentransfer file repositori ke instabox..."
tar --exclude='db-gateway' --exclude='.env' --exclude='node_modules' -czf - . | instabox ssh "$BOX_NAME" -- "mkdir -p /data/workspace/db-gateway && tar -xzf - -C /data/workspace/db-gateway"

echo "==> 3. Membangun (Build) binary Go di instabox..."
instabox exec "$BOX_NAME" --cwd "/data/workspace/db-gateway" -- go build -o db-gateway ./cmd/gateway

echo "==> 4. Menjalankan unit test di instabox..."
instabox exec "$BOX_NAME" --cwd "/data/workspace/db-gateway" -- go test -v ./internal/gateway/...

echo "==> 5. Menjalankan db-gateway di background..."
instabox exec --background "$BOX_NAME" --cwd "/data/workspace/db-gateway" -- ./db-gateway

echo "==> 6. Memublikasikan port $PORT..."
PUB_URL=$(instabox port publish "$BOX_NAME" "$PORT" --public --json | jq -r '.url // empty' 2>/dev/null || true)
if [ -z "$PUB_URL" ] || [ "$PUB_URL" = "null" ]; then
  PUB_URL=$(instabox port publish "$BOX_NAME" "$PORT" --public | grep -o 'https://[^[:space:]]*' | head -n1)
fi

echo ""
echo "============================================================"
echo "✨ Deploy ke instabox BERHASIL!"
echo "🔗 URL Browser: $PUB_URL"
echo "============================================================"

if command -v xdg-open >/dev/null 2>&1; then
  xdg-open "$PUB_URL" >/dev/null 2>&1 &
elif command -v open >/dev/null 2>&1; then
  open "$PUB_URL" >/dev/null 2>&1 &
fi
