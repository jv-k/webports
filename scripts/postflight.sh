#!/usr/bin/env bash
# Post-tag gates, run by VerBump as POST_TAG_CMD (see .verbumprc) after the
# bump commit and tag exist and before anything is pushed. If this fails,
# nothing is public: undo the tag with `verbump --undo X.Y.Z`.
set -euo pipefail
cd "$(dirname "$0")/.."

if [ -n "$(git status --porcelain)" ]; then
  echo "working tree is not clean after the bump" >&2
  exit 1
fi

version="$(sed -n 's/^  "version": "\(.*\)",$/\1/p' package.json)"
tag="$(git describe --exact-match --tags HEAD 2>/dev/null || true)"
if [ "$tag" != "v$version" ]; then
  echo "HEAD is tagged '${tag:-nothing}', but package.json says $version" >&2
  exit 1
fi

if ! grep -q "^## $version\$" CHANGELOG.md; then
  echo "CHANGELOG.md has no '## $version' section; write it before releasing" >&2
  exit 1
fi

# The binary must report the version it is tagged with.
bin="$(mktemp -d)/webports"
go build -ldflags "-X main.version=$version" -o "$bin" .
"$bin" --version | grep -qx "webports $version"
go test -count=1 ./...
echo "postflight ok"
