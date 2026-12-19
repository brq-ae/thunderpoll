#!/bin/sh
# Builds the screens and the single self-contained app file.
set -eu
cd "$(dirname "$0")/.."
(cd web && npm run build && npm run size)
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION:-dev}" -o bin/thunderpoll ./cmd/thunderpoll
if ldd bin/thunderpoll >/dev/null 2>&1; then
  echo "bin/thunderpoll needs outside libraries; it must be self-contained" >&2
  exit 1
fi
