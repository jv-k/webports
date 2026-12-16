#!/usr/bin/env bash
#
# scripts/screenshots.sh: regenerate the README pictures. Each one is a still
# PNG; there is no animated demo.
#
#   img/screenshot.png       freeze, `webports --help`: the wordmark and help
#   img/table.png            freeze, a real `webports` run, 104 columns wide
#   img/narrow.png           freeze, the same run 44 columns wide (cards)
#   img/wordmark-dark.png,   rsvg-convert, the README's wordmark from
#   img/wordmark-light.png   internal/brand, for a dark and a light page
#
# Usage:
#   bash scripts/screenshots.sh            # all of them
#   bash scripts/screenshots.sh help       # just the help PNG
#   bash scripts/screenshots.sh table      # the wide and narrow runs
#   bash scripts/screenshots.sh wordmark   # just the wordmark PNGs
#
# The table shots list whatever web servers are running, so
# .github/workflows/screenshots.yml renders them on a clean CI runner, with
# the servers from scripts/demo-servers.sh. A local run shows your own
# servers and folders too.
#
# Requires: go, freeze and rsvg-convert, plus node, python3 and php for the
# demo servers. Install: brew install charmbracelet/tap/freeze librsvg

set -eo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

target="${1:-all}"

need() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "screenshots: $1 not found on PATH. Install with: brew install $2" >&2
    exit 127
  fi
}
need go go
need rsvg-convert librsvg
[ "$target" = wordmark ] || need freeze charmbracelet/tap/freeze

# Build with the version from package.json, so the help shows the release
# version and not a development one.
version="$(sed -n 's/^  "version": "\(.*\)",$/\1/p' package.json)"
mkdir -p img .scratch/bin
go build -ldflags "-X main.version=${version}" -o .scratch/bin/webports .
export PATH="$REPO_ROOT/.scratch/bin:$PATH"

# Colour on, though the output goes to a pipe, and dark colours on the dark
# window, without asking the terminal.
export CLICOLOR_FORCE=1 WEBPORTS_THEME=dark COLORTERM=truecolor

# shoot <output.png> <webports args...>: runs webports and draws its coloured
# output in a window with the Monokai Pro "Carbon" background of jv-k's
# other tools. The output is piped in: freeze --execute captured nothing on
# Linux runners.
shoot() {
  local out="$1"
  shift
  webports "$@" | freeze --language ansi --output "$out" \
    --window --background "#191816" --margin 0 --padding 20,28 \
    --border.radius 10 --font.family "JetBrains Mono" --font.size 15 --line-height 1.3
}

render_wordmark() {
  local variant
  for variant in dark light; do
    go run ./cmd/wordmark "$variant" | rsvg-convert -o "img/wordmark-$variant.png"
  done
}

render_help() {
  shoot img/screenshot.png --help --width 96
}

render_table() {
  bash scripts/demo-servers.sh start
  trap 'bash scripts/demo-servers.sh stop' EXIT
  shoot img/table.png --width 104
  shoot img/narrow.png --width 44
}

case "$target" in
  wordmark) render_wordmark ;;
  help) render_help ;;
  table) render_table ;;
  all)
    render_wordmark
    render_help
    render_table
    ;;
  *)
    echo "screenshots: unknown target '$target'" >&2
    echo "  expected: help | table | wordmark | all" >&2
    exit 2
    ;;
esac

echo "screenshots: wrote img/"
