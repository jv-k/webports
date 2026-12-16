#!/usr/bin/env bash
# A real run: start a web server, then check that webports lists it with the
# right kind and title. CI and the release preflight both run it.
set -euo pipefail
cd "$(dirname "$0")/.."

# On Windows (Git Bash), the binary needs its .exe suffix, and python3 can be
# a stub that opens the Microsoft Store, so use python.
python=python3
[ "${OS:-}" = Windows_NT ] && python=python

tmp="$(mktemp -d)"
trap 'kill "$server" 2>/dev/null || true; rm -rf "$tmp" 2>/dev/null || true' EXIT
bin="$tmp/webports$(go env GOEXE)"
go build -o "$bin" .
printf '<!doctype html><title>webports smoke test</title>\n' > "$tmp/index.html"
(cd "$tmp" && exec "$python" -m http.server 18765 --bind 127.0.0.1) >/dev/null 2>&1 &
server=$!
for _ in $(seq 1 40); do
  curl -fs -o /dev/null http://127.0.0.1:18765/ && break
  sleep 0.25
done

out="$("$bin" --json)"
grep -q '"port": 18765' <<< "$out"
grep -q '"kind": "Python http.server"' <<< "$out"
grep -q '"title": "webports smoke test"' <<< "$out"
"$bin" --width 40 > /dev/null
echo "smoke ok"
