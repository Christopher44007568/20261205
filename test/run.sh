#!/usr/bin/env bash
# End-to-end check: builds the Go server, starts it on a free local port,
# then runs the jsdom browser harness against it.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

# Keep build artifacts off a potentially full tmpfs.
mkdir -p "$ROOT/.tmp-go"
export GOTMPDIR="$ROOT/.tmp-go"
export GOCACHE="${GOCACHE:-$ROOT/.cache-go}"

go build -o ./bidiform-test ./cmd/server

PORT="$(python3 -c 'import socket;s=socket.socket();s.bind(("127.0.0.1",0));print(s.getsockname()[1]);s.close()')"
echo "$PORT" > ./test/.port

./bidiform-test -addr "127.0.0.1:$PORT" -web web &
SRV_PID=$!
trap 'kill "$SRV_PID" 2>/dev/null || true' EXIT

for _ in $(seq 1 40); do
  curl -sf -o /dev/null "http://127.0.0.1:$PORT/api/records" && break
  sleep 0.25
done

node test/browser_harness.mjs
