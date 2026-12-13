#!/usr/bin/env bash
# Runs px0 on dummy data, with no network, account or real model.
#
#   scripts/dummy.sh          # start px0 on the dummy workspace (open the URL it prints)
#   scripts/dummy.sh check    # start one on a free port, run the smoke test, stop it
#
# What it sets up, all under .dummy/ (gitignored):
#   workspace/   a tiny Go repo with two commits and a github.com/dummy-org origin
#   bin/claude   framework v2's dummy harness, answering from dummy-data/harness-script.json
#   bin/gh       a fake GitHub CLI serving PR #7 from dummy-data/gh/
#   home/        HOME, config and cache, so your real px0 settings are untouched
set -euo pipefail
cd "$(dirname "$0")/.."
root=$(pwd)
mode=${1:-start}
port=${PX0_DUMMY_PORT:-7788}
d=$root/.dummy

[ -f framework/agent_delegation_framework/go/go.mod ] || git submodule update --init framework >/dev/null
mkdir -p "$d/bin" "$d/home"
if [ ! -f web/app.js ]; then
  node scripts/build-web.js >/dev/null
fi
go build -o "$d/bin/px0" .
(cd framework/agent_delegation_framework/go && go build -o "$d/bin/claude" ./cmd/dummy-harness)
cp dummy-data/gh/gh dummy-data/gh/*.json dummy-data/gh/*.diff "$d/bin/"
dummy-data/make-workspace.sh "$d/workspace" >/dev/null
rm -rf "$d/home" "$d/state" && mkdir -p "$d/home"

REAL_HOME=$HOME
export PATH="$d/bin:$PATH"
export HOME="$d/home" XDG_CONFIG_HOME="$d/home/.config" XDG_CACHE_HOME="$d/home/.cache"
export DUMMY_HARNESS_SCRIPT="$root/dummy-data/harness-script.json" DUMMY_HARNESS_STATE="$d/state"
unset GH_TOKEN GITHUB_TOKEN


if [ "$mode" != check ]; then
  "$d/bin/px0" -no-open -no-update -no-telemetry -agent claude -port "$port" "$d/workspace" > >(tee "$d/px0.log") 2>&1 &
  pid=$!
  echo $pid >"$d/px0.pid"
  trap 'kill $pid 2>/dev/null' INT TERM
  for _ in $(seq 1 100); do
    url=$(sed -n 's/^ *url: *\(http[^ ]*\).*/\1/p' "$d/px0.log" 2>/dev/null | head -1)
    [ -n "$url" ] && curl -sf "$url/api/meta" >/dev/null 2>&1 && break
    sleep 0.1
  done
  port=${url##*:}  # px0 moves to another port when this one is taken
  echo "px0 on dummy data: $url"
  # Show the dummy run as its own Launchpad card, "px0 (dummy)", when Node is around.
  lp=framework/bundled_apps/launchpad/scripts/launchpad.sh
  if [ "${LAUNCHPAD_REGISTER:-1}" != 0 ] && command -v node >/dev/null 2>&1; then
    HOME="$REAL_HOME" "$lp" register launchpad.yml --port "$port" --pid-file "$d/px0.pid" --workspace "$root" \
      --id-suffix=-dummy --name-suffix=" (dummy)" --start=scripts/dummy.sh || true
  fi
  wait $pid
  exit
fi

# Port 0: px0 picks a free port, so a px0 you already run is never in the way.
"$d/bin/px0" -no-open -no-update -no-telemetry -no-lsp -agent claude -port 0 "$d/workspace" >"$d/px0.log" 2>&1 &
pid=$!
trap 'kill $pid 2>/dev/null; wait $pid 2>/dev/null || true' EXIT
url=
for _ in $(seq 1 100); do
  url=$(sed -n 's/^ *url: *\(http[^ ]*\).*/\1/p' "$d/px0.log" | head -1)
  [ -n "$url" ] && curl -sf "$url/api/meta" >/dev/null 2>&1 && break
  kill -0 $pid 2>/dev/null || { cat "$d/px0.log"; exit 1; }
  sleep 0.1
done
if ! python3 dummy-data/check.py "$url" "$d/workspace"; then
  echo "--- px0 log (.dummy/px0.log)"; tail -40 "$d/px0.log"; exit 1
fi
