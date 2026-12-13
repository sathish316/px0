#!/usr/bin/env bash
# Starts px0 in the background and registers it with the shared Launchpad
# (framework v2's bundled_apps/launchpad). Launchpad's Start button runs this;
# you can run it yourself too. Stop is Launchpad sending SIGTERM to px0's pid.
#
#   scripts/px0-launchpad.sh [workspace]    # default: PX0_WORKSPACE, else this repo
#
#   PX0_PORT=7777          port px0 listens on
#   LAUNCHPAD_REGISTER=0   start px0 without registering
#
# Registering needs Node (no npm packages). px0 itself never does: without
# Node, px0 still starts and this prints a note instead.
set -euo pipefail
cd "$(dirname "$0")/.."
root=$(pwd)
ws=${1:-${PX0_WORKSPACE:-$root}}
port=${PX0_PORT:-7777}
# Kept with px0's own config, never inside a repo (see AGENT.md, No Workspace Litter).
if [ -n "${XDG_CONFIG_HOME:-}" ]; then run=$XDG_CONFIG_HOME/px0/launchpad; else run=$HOME/.px0/launchpad; fi
mkdir -p "$run"

bin=$root/px0
if [ ! -x "$bin" ]; then
  if command -v px0 >/dev/null 2>&1; then bin=$(command -v px0); else make -s build >/dev/null; fi
fi

if [ -f "$run/px0.pid" ] && kill -0 "$(cat "$run/px0.pid")" 2>/dev/null; then
  port=$(cat "$run/px0.port" 2>/dev/null || echo "$port")
  echo "px0 is already running (pid $(cat "$run/px0.pid")) at http://localhost:$port/"
else
  nohup "$bin" -no-open -port "$port" "$ws" >"$run/px0.log" 2>&1 &
  echo $! >"$run/px0.pid"
  for _ in $(seq 1 100); do
    url=$(sed -n 's/^ *url: *\(http[^ ]*\).*/\1/p' "$run/px0.log" | head -1)
    [ -n "$url" ] && curl -sf "$url/api/meta" >/dev/null 2>&1 && break
    kill -0 "$(cat "$run/px0.pid")" 2>/dev/null || { cat "$run/px0.log" >&2; exit 1; }
    sleep 0.1
  done
  port=${url##*:}  # px0 moves to another port when this one is taken
  echo "$port" >"$run/px0.port"
  echo "px0 is running (pid $(cat "$run/px0.pid")) at http://localhost:$port/  log: $run/px0.log"
fi

if [ "${LAUNCHPAD_REGISTER:-1}" = 0 ]; then exit 0; fi
lp=$root/framework/bundled_apps/launchpad/scripts/launchpad.sh
if [ ! -x "$lp" ] || ! command -v node >/dev/null 2>&1; then
  echo "note: not registered with Launchpad (needs Node and the framework/ submodule)." >&2
  exit 0
fi
"$lp" register "$root/launchpad.yml" --port "$port" --pid-file "$run/px0.pid" --workspace "$root" \
  ${LAUNCHPAD_ID_SUFFIX:+--id-suffix="$LAUNCHPAD_ID_SUFFIX"} \
  ${LAUNCHPAD_NAME_SUFFIX:+--name-suffix="$LAUNCHPAD_NAME_SUFFIX"} \
  ${LAUNCHPAD_START:+--start="$LAUNCHPAD_START"} || echo "note: Launchpad registration failed; px0 is still running." >&2
