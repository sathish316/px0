#!/usr/bin/env sh
# Run px0 from this checkout's local build, building it first when it is missing or stale.
#   ./start.sh [px0 args, e.g. a repo path or -port 8080]
# Defaults to the directory you run it from. For hot reload use ./start-dev.sh instead.
set -eu
HERE=$(CDPATH= cd -- "$(dirname "$0")" && pwd)
START=$(pwd)
cd "$HERE"

stale() {
  [ -x px0 ] || return 0
  [ -n "$(find . \( -path ./node_modules -o -path ./electron -o -path ./dist -o -path ./bench-repos -o -path ./.git \) -prune -o \
    -type f \( -name '*.go' -o -name go.mod -o -name go.sum -o -name VERSION -o -path './web/*' -o -path './catalog/*' -o -path './prgrok/*' \) \
    ! -path ./web/app.js ! -name '*.gz' ! -name '*.min.js' -newer px0 -print -quit)" ]
}

if stale; then
  echo "[start] building px0..."
  make build
fi
sh "$HERE/scripts/seed-catalog.sh"
[ $# -gt 0 ] || set -- "$START"
exec "$HERE/px0" "$@"
