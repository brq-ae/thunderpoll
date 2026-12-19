#!/bin/sh
# Every check, quickest first. Run it before each commit.
set -eu
cd "$(dirname "$0")/.."
bad=$(gofmt -l cmd internal web/embed.go)
[ -z "$bad" ] || { echo "Run gofmt on: $bad" >&2; exit 1; }
(cd web && npm run check)
scripts/build.sh
# -trimpath matches the build, so the database engine is compiled only once.
go vet -trimpath ./...
go test -trimpath ./...
(cd web && npm run e2e)
echo "All checks passed."
