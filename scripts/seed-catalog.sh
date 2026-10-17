#!/usr/bin/env sh
# Seed the user's editable refactor catalog from the bundled default.
# Never overwrites: if RefactorCatalog.md already exists it is left alone.
# Location matches px0's settings dir: $XDG_CONFIG_HOME/px0 or ~/.px0.
set -eu
ROOT=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
BASE="${XDG_CONFIG_HOME:+$XDG_CONFIG_HOME/px0}"
BASE="${BASE:-$HOME/.px0}"
DEST="$BASE/data/catalog"
if [ ! -e "$DEST/RefactorCatalog.md" ]; then
  mkdir -p "$DEST"
  cp "$ROOT/catalog/RefactorCatalog.md" "$DEST/RefactorCatalog.md"
  echo "seeded $DEST/RefactorCatalog.md"
fi
