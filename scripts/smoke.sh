#!/usr/bin/env bash
# A real run: start a web server, then check that webports lists it with the
# right kind and title. CI and the release preflight both run it.
set -euo pipefail
cd "$(dirname "$0")/.."

tmp="$(mktemp -d)"
trap 'kill "$server" 2>/dev/null || true; rm -rf "$tmp"' EXIT
go build -o "$tmp/webports" .
printf '<!doctype html><title>webports smoke test</title>\n' > "$tmp/index.html"
(cd "$tmp" && exec python3 -m http.server 18765 --bind 127.0.0.1) >/dev/null 2>&1 &
server=$!
for _ in $(seq 1 40); do
  curl -fs -o /dev/null http://127.0.0.1:18765/ && break
  sleep 0.25
done

out="$("$tmp/webports" --json)"
grep -q '"port": 18765' <<< "$out"
grep -q '"kind": "Python http.server"' <<< "$out"
grep -q '"title": "webports smoke test"' <<< "$out"
"$tmp/webports" --width 40 > /dev/null
echo "smoke ok"
