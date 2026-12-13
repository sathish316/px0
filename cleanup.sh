#!/usr/bin/env sh
# Remove every build file generated in this checkout. Source files are untouched.
#   ./cleanup.sh
# Does not touch installed copies (~/.local/bin/px0*, ~/.local/share/px0-ide) or bench-repos/.
set -eu
cd "$(CDPATH= cd -- "$(dirname "$0")" && pwd)"

rm -f px0 px0.exe *.test *.prof *.out
rm -rf dist build electron/node_modules
rm -f web/vendor/*.min.js web/vendor/*.min.js.gz
# go:embed needs web/app.js to exist, so leave an empty placeholder (same as `make clean`).
: > web/app.js
echo "cleaned: px0, dist/, electron/node_modules/, web/app.js, web/vendor/*.min.js[.gz], test/profile outputs"
