#!/bin/sh
# Every check, quickest first. Run it before each commit.
set -eu
cd "$(dirname "$0")/.."
bad=$(gofmt -l cmd internal web/embed.go)
[ -z "$bad" ] || { echo "Run gofmt on: $bad" >&2; exit 1; }
(cd web && npm run check)
scripts/build.sh
version=$(bin/thunderpoll version)
newest=$(sed -n 's/^## v\([^ ]*\).*/\1/p' CHANGELOG.md | head -1)
ref=${GITHUB_REF:-}
tag=${ref#refs/tags/v}
if [ "$version" != "$newest" ] || { [ "$tag" != "$ref" ] && [ "$tag" != "$version" ]; }; then
  echo "Version mismatch: app $version, changelog $newest, tag ${ref:-none}" >&2
  exit 1
fi
# -trimpath matches the build, so the database engine is compiled only once.
go vet -trimpath ./...
go test -trimpath ./...
(cd web && npm run e2e)
echo "All checks passed."
