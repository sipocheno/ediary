#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TMPDIR_E2E="$(mktemp -d)"
PORT="${EDIARY_E2E_PORT:-18765}"
TOKEN="${EDIARY_E2E_TOKEN:-e2e-test-token-123456}"
PID=""

cleanup() {
  if [ -n "$PID" ]; then
    kill "$PID" 2>/dev/null || true
    wait "$PID" 2>/dev/null || true
  fi
  rm -rf "$TMPDIR_E2E"
}
trap cleanup EXIT

cd "$ROOT"
echo "==> Building CLI binary for E2E..."
CGO_ENABLED=0 go build -trimpath -o "$TMPDIR_E2E/ediary" ./cmd/ediary

echo "==> Starting ediary web server on 127.0.0.1:$PORT..."
EDIARY_WEB_TOKEN="$TOKEN" "$TMPDIR_E2E/ediary" \
  -db "$TMPDIR_E2E/diary.db" \
  -config "$TMPDIR_E2E/config.json" \
  -web \
  -web-addr "127.0.0.1:$PORT" \
  -web-token "$TOKEN" >"$TMPDIR_E2E/server.log" 2>&1 &
PID=$!

READY=0
for _ in $(seq 1 40); do
  if curl -sf "http://127.0.0.1:$PORT/" >/dev/null 2>&1; then
    READY=1
    break
  fi
  sleep 0.25
done
if [ "$READY" -ne 1 ]; then
  echo "ERROR: ediary server failed to start:"
  cat "$TMPDIR_E2E/server.log" || true
  exit 1
fi

echo "==> Running Playwright E2E suite..."
cd "$ROOT/frontend"
EDIARY_E2E_URL="http://127.0.0.1:$PORT" EDIARY_E2E_TOKEN="$TOKEN" bun run test:e2e
