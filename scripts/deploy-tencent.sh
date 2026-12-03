#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
HOST="${1:-tencent-4c4g}"
REMOTE_DIR="/opt/toolbay"

echo "==> [1/4] Building ToolBay Studio frontend..."
cd "$ROOT_DIR/web"
npm run build

echo "==> [2/4] Cross-compiling static Linux amd64 binary..."
cd "$ROOT_DIR"
mkdir -p build
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o build/toolbay-linux-amd64 ./cmd/toolbay

echo "==> [3/4] Uploading artifacts to $HOST:$REMOTE_DIR..."
ssh "$HOST" "sudo mkdir -p $REMOTE_DIR && sudo chown \$(id -un):\$(id -gn) $REMOTE_DIR"
scp build/toolbay-linux-amd64 deploy/Dockerfile deploy/docker-compose.yml "$HOST:$REMOTE_DIR/"

echo "==> [4/4] Starting container on $HOST..."
ssh "$HOST" "cd $REMOTE_DIR && sudo docker compose up -d --build"
echo "Done!"
