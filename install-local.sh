#!/usr/bin/env sh
# Build px0 from this checkout and install both `px0` and `px0-ide` so they run from any directory.
# (install.sh is the public installer that downloads a release; this one uses your local code.)
#
# Usage:   ./install-local.sh
# Result:  px0 and px0-ide in ~/.local/bin; px0-ide's app files in ~/.local/share/px0-ide.
#
# Environment variables:
#   INSTALL_DIR  - where the launchers go (default: ~/.local/bin)
#   APP_DIR      - where px0-ide's app and server binary live (default: ~/.local/share/px0-ide)

set -eu

ROOT="$(cd "$(dirname "$0")" && pwd)"
INSTALL_DIR="${INSTALL_DIR:-$HOME/.local/bin}"
export INSTALL_DIR
export APP_DIR="${APP_DIR:-$HOME/.local/share/px0-ide}"

# px0-ide first: it seeds the catalogs, builds ./px0 and installs the Electron app.
sh "$ROOT/install-ide.sh"

printf ' › Installing px0 to %s...\n' "$INSTALL_DIR"
mkdir -p "$INSTALL_DIR"
rm -f "$INSTALL_DIR/px0" # new inode: macOS kills a binary overwritten in place (exit 137)
cp "$ROOT/px0" "$INSTALL_DIR/px0"
chmod +x "$INSTALL_DIR/px0"
printf ' ✓ Installed %s\n' "$INSTALL_DIR/px0"
