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
# Requires: go, freeze, rsvg-convert, curl and xz, plus node, python3 and
# php for the demo servers. Install: brew install charmbracelet/tap/freeze librsvg
#
# The shots embed JetBrains Mono Nerd Font, downloaded once into
# .scratch/fonts and checked against a pinned SHA-256: the help's rounded
# headings use Powerline round caps, which plain JetBrains Mono lacks.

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

# Colour on, though the output goes to a pipe, and the dark palette for the
# dark window, without querying the terminal's background colour.
export CLICOLOR_FORCE=1 WEBPORTS_THEME=dark COLORTERM=truecolor

# Nerd Fonts v3.5.1, JetBrainsMono.tar.xz, and the SHA-256 that GitHub
# publishes for that release asset.
font_url="https://github.com/ryanoasis/nerd-fonts/releases/download/v3.5.1/JetBrainsMono.tar.xz"
font_sha="04d5e8f903693f9dd13e16f867e994834e681eb3c72c0d337a770dcda09010cf"
font_dir="$REPO_ROOT/.scratch/fonts"
font_file="$font_dir/JetBrainsMonoNerdFontMono-Regular.ttf"

# fetch_font downloads and unpacks the font unless it is already there, and
# makes it visible to fontconfig. freeze embeds the font in its SVG, but the
# PNG renderer on Linux ignores that and looks fonts up through fontconfig.
# A private config that adds .scratch/fonts to the system fonts does that
# without installing the font anywhere.
fetch_font() {
  if [ ! -f "$font_file" ]; then
    mkdir -p "$font_dir"
    curl -fsSL -o "$font_dir/JetBrainsMono.tar.xz" "$font_url"
    echo "$font_sha  $font_dir/JetBrainsMono.tar.xz" | shasum -a 256 -c - >/dev/null
    tar -xJf "$font_dir/JetBrainsMono.tar.xz" -C "$font_dir" JetBrainsMonoNerdFontMono-Regular.ttf
    rm "$font_dir/JetBrainsMono.tar.xz"
  fi
  cat > "$font_dir/fonts.conf" <<CONF
<?xml version="1.0"?>
<!DOCTYPE fontconfig SYSTEM "fonts.dtd">
<fontconfig>
  <include ignore_missing="yes">/etc/fonts/fonts.conf</include>
  <include ignore_missing="yes">/opt/homebrew/etc/fonts/fonts.conf</include>
  <include ignore_missing="yes">/usr/local/etc/fonts/fonts.conf</include>
  <dir>$font_dir</dir>
  <cachedir>$font_dir/cache</cachedir>
</fontconfig>
CONF
  export FONTCONFIG_FILE="$font_dir/fonts.conf"
}

# shoot <output.png> <webports args...>: runs webports and draws its coloured
# output in a window with the Monokai Pro "Carbon" background of jv-k's
# other tools. The output is piped in: freeze --execute captured nothing on
# Linux runners.
shoot() {
  local out="$1"
  shift
  fetch_font
  webports "$@" | freeze --language ansi --output "$out" \
    --window --background "#191816" --margin 0 --padding 20,28 \
    --border.radius 10 --font.file "$font_file" --font.family "JetBrainsMono Nerd Font Mono" \
    --font.size 15 --line-height 1.3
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
