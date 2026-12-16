#!/usr/bin/env bash
# Pre-bump gates, run by VerBump as PRE_BUMP_CMD (see .verbumprc) after its own
# preflights and before it touches a file. A failure here changes nothing.
set -euo pipefail
cd "$(dirname "$0")/.."

if [ -n "$(git status --porcelain)" ]; then
  echo "working tree is not clean; commit or stash first" >&2
  exit 1
fi

branch="$(git symbolic-ref --quiet --short HEAD || true)"
if [ "$branch" != "main" ]; then
  echo "on ${branch:-a detached HEAD}; releases are cut from main" >&2
  exit 1
fi

if [ -n "$(gofmt -l .)" ]; then
  echo "gofmt would change these files:" >&2
  gofmt -l . >&2
  exit 1
fi
go vet ./...
go test -race -count=1 ./...
bash scripts/smoke.sh
echo "preflight ok"
