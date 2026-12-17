#!/usr/bin/env bash
#
# scripts/demo-servers.sh: start or stop the four real web servers that the
# README screenshots show. Each one binds to 127.0.0.1 only, so no network
# address appears in a screenshot.
#
#   bash scripts/demo-servers.sh start   # Vite, Node, Python and PHP
#   bash scripts/demo-servers.sh stop
#
# The projects live under $WEBPORTS_DEMO_ROOT (default ~/code), so the DIR
# column shows short paths such as ~/code/storefront. The screenshots are
# rendered on CI: a local run also lists your own servers.

set -euo pipefail

root="${WEBPORTS_DEMO_ROOT:-$HOME/code}"
pidfile="${TMPDIR:-/tmp}/webports-demo.pids"

page() { printf '<!doctype html><html><head><title>%s</title></head><body>%s</body></html>\n' "$1" "$1"; }

start() {
  set -m # job control: each server gets its own process group, which stop kills
  mkdir -p "$root"/{storefront,api,docs,shop}
  : >| "$pidfile"

  # Vite: a real dev server, started through npx.
  page "Storefront" >| "$root/storefront/index.html"
  (cd "$root/storefront" && exec npx --yes vite@8 --host 127.0.0.1 --port 5173 --strictPort) >/dev/null 2>&1 &
  echo $! >> "$pidfile"

  # Node: a small HTTP server with an HTML home page.
  cat >| "$root/api/server.js" <<'JS'
require('http').createServer((req, res) => {
  res.setHeader('Content-Type', 'text/html');
  res.end('<!doctype html><title>API playground</title>');
}).listen(3000, '127.0.0.1');
JS
  (cd "$root/api" && exec node server.js) >/dev/null 2>&1 &
  echo $! >> "$pidfile"

  # Python's built-in file server.
  page "Team docs" >| "$root/docs/index.html"
  (cd "$root/docs" && exec python3 -m http.server 8000 --bind 127.0.0.1) >/dev/null 2>&1 &
  echo $! >> "$pidfile"

  # PHP's built-in server.
  page "Shop admin" >| "$root/shop/index.php"
  (cd "$root/shop" && exec php -S 127.0.0.1:8080) >/dev/null 2>&1 &
  echo $! >> "$pidfile"

  # Wait until every server returns a response, so the screenshot shows all four.
  local port attempts
  for port in 5173 3000 8000 8080; do
    attempts=0
    until curl -fs -o /dev/null "http://127.0.0.1:$port/"; do
      attempts=$((attempts + 1))
      if [ "$attempts" -gt 120 ]; then
        echo "demo-servers: no response on port $port" >&2
        exit 1
      fi
      sleep 0.5
    done
  done
}

stop() {
  [ -f "$pidfile" ] || return 0
  while read -r pid; do
    # Each server is the leader of its subshell's process group; kill the
    # group, so npx's child (the real Vite) stops too.
    kill -- "-$pid" 2>/dev/null || kill "$pid" 2>/dev/null || true
  done < "$pidfile"
  rm -f "$pidfile"
}

case "${1:-start}" in
  start) start ;;
  stop) stop ;;
  *) echo "usage: demo-servers.sh start|stop" >&2; exit 2 ;;
esac
