#!/bin/sh
# Runs every check: vet, unit tests with the race detector, a Windows compile check, and the
# extension-protocol tests (needs Node.js 18 or newer; skipped when node is not installed).
# Needs Go 1.24 or newer; the relay's media tests need ffmpeg.
set -e
cd "$(dirname "$0")"
echo "== relay"
(cd relay && gofmt -l . | (! grep .) && go vet ./... && GOOS=windows go vet . && go test -race -count=1 ./...)
if command -v node >/dev/null 2>&1; then
  echo "== extension protocol tests"
  TMP=$(mktemp -d)
  (cd relay && go build -o "$TMP/simplevoice-relay-test" . && for f in tests/*.test.js; do RELAY_BIN="$TMP/simplevoice-relay-test" node --test "$f"; done)
  rm -rf "$TMP"
fi
echo "== setup (needs the payload: the Windows build makes it)"
sh ./windows/build.sh >/dev/null
(cd setup && gofmt -l . | (! grep .) && go vet . && GOOS=windows go vet . && go test -race -count=1 .)
echo "ALL CHECKS PASSED"
