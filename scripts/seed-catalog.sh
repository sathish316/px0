#!/usr/bin/env sh
# Seed the user's editable catalogs (refactor strategies, code smells) from the bundled defaults.
# Never overwrites: a catalog file that already exists is left alone.
# Location matches px0's settings dir: $XDG_CONFIG_HOME/px0 or ~/.px0.
set -eu
ROOT=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
BASE="${XDG_CONFIG_HOME:+$XDG_CONFIG_HOME/px0}"
BASE="${BASE:-$HOME/.px0}"
DEST="$BASE/data/catalog"
for NAME in RefactorCatalog.md CodeSmellCatalog.md; do
  if [ ! -e "$DEST/$NAME" ]; then
    mkdir -p "$DEST"
    cp "$ROOT/catalog/$NAME" "$DEST/$NAME"
    echo "seeded $DEST/$NAME"
  fi
done
