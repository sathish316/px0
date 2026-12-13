#!/usr/bin/env bash
# Builds px0's dummy workspace: a tiny Go project in a git repo with two
# commits and a GitHub-looking origin that is never contacted.
#
#   dummy-data/make-workspace.sh <dir>     # default: .dummy/workspace
set -euo pipefail
dir=${1:-.dummy/workspace}
rm -rf "$dir"
mkdir -p "$dir"
cd "$dir"
git init -q -b main
git config user.name "Dummy Dev"
git config user.email "dummy@example.invalid"
git config commit.gpgsign false

cat > README.md <<'MD'
# greeter

A tiny package px0's dummy data uses for its demo workspace.
MD
cat > go.mod <<'MOD'
module example.invalid/greeter

go 1.25
MOD
cat > greet.go <<'GO'
package greet

// Hello greets someone by name.
func Hello(name string) string {
	return "Hello, " + name + "!"
}
GO
git add -A
GIT_AUTHOR_DATE=2026-01-05T10:00:00Z GIT_COMMITTER_DATE=2026-01-05T10:00:00Z git commit -q -m "Add Hello greeting"

cat >> greet.go <<'GO'

// Goodbye says farewell, so callers can end a conversation politely.
func Goodbye(name string) string {
	return "Goodbye, " + name + "."
}
GO
GIT_AUTHOR_DATE=2026-01-06T10:00:00Z GIT_COMMITTER_DATE=2026-01-06T10:00:00Z git commit -q -am "Add farewell greeting"

git remote add origin https://github.com/dummy-org/greeter.git
echo "dummy workspace ready in $(pwd)"
