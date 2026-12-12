#!/bin/bash
# Runs the tests of the packages a change touches: the packages of the
# files changed since BASE (committed, staged, unstaged and untracked),
# and, unless --direct, every package that imports them (in its code or
# its tests), as `go list` reports the module's import graph.
#
#   scripts/test-changed.sh                     # since origin/main
#   scripts/test-changed.sh --base HEAD~3       # since a commit
#   scripts/test-changed.sh --direct            # only the changed packages
#   scripts/test-changed.sh --list              # print the packages, run nothing
#   scripts/test-changed.sh -- -run TestFoo -v  # flags after -- go to go test
#
# P (default 2) is go test -p. A change to go.mod, go.sum or go.work
# tests everything. Files outside any package (docs, scripts) test
# nothing; a file in a package's directory that is not Go (an embedded
# locale, a testdata file) tests that package.
set -euo pipefail
cd "$(dirname "$0")/.."

base="" direct=0 list=0
while [ $# -gt 0 ]; do
	case "$1" in
	--base) base="$2"; shift 2 ;;
	--direct) direct=1; shift ;;
	--list) list=1; shift ;;
	--) shift; break ;;
	*) echo "test-changed: unknown option $1" >&2; exit 2 ;;
	esac
done
if [ -z "$base" ]; then
	for b in origin/main; do
		if git rev-parse -q --verify "$b" >/dev/null; then base=$b; break; fi
	done
fi
from=$(git merge-base "$base" HEAD)
module=$(go list -m)

changed=$( { git diff --name-only "$from" HEAD; git diff --name-only HEAD; git ls-files --others --exclude-standard; } | sort -u)
# go.mod changed in the work tree only in its replace lines (a Mac's
# local clones of mygo and actnowkit) is not a change to test.
if ! git diff --name-only "$from" HEAD | grep -qx -e go.mod -e go.sum &&
	[ -z "$(git diff -U0 HEAD -- go.mod | grep '^[-+][^-+]' | grep -v '=>' || true)" ]; then
	changed=$(printf '%s\n' "$changed" | grep -vx -e go.mod -e go.sum || true)
fi
if [ -z "$changed" ]; then
	echo "test-changed: nothing changed since $base" >&2
	exit 0
fi

all=0
dirs=""
while IFS= read -r f; do
	case "$f" in
	go.mod | go.sum | go.work | go.work.sum) all=1 ;;
	esac
	d=$(dirname "$f")
	# The package the file belongs to: its directory, or the nearest one
	# above it with Go files (testdata/, locales/ under a package).
	while [ "$d" != "." ]; do
		if compgen -G "$d/*.go" >/dev/null; then
			dirs+="./$d"$'\n'
			break
		fi
		d=$(dirname "$d")
	done
done <<<"$changed"

if [ $all = 1 ]; then
	pkgs=$(go list ./...)
else
	seeds=$(printf '%s' "$dirs" | sort -u | grep -v '^$' || true)
	if [ -z "$seeds" ]; then
		echo "test-changed: no Go package changed since $base" >&2
		exit 0
	fi
	# Packages gone (a moved directory) are not listed.
	seeds=$(go list -e -f '{{if not .Error}}{{.ImportPath}}{{end}}' $seeds 2>/dev/null | grep -v '^$' || true)
	if [ $direct = 1 ]; then
		pkgs=$seeds
	else
		# The reverse import graph of the module, tests' imports included,
		# walked from the changed packages.
		pkgs=$(go list -f '{{.ImportPath}} {{join .Imports " "}} {{join .TestImports " "}} {{join .XTestImports " "}}' ./... |
			SEEDS="$seeds" awk -v mod="$module" '
				{ for (i = 2; i <= NF; i++) if (index($i, mod) == 1) users[$i] = users[$i] " " $1 }
				END {
					n = split(ENVIRON["SEEDS"], q, "\n") # (BSD awk: no newline in -v)
					for (i = 1; i <= n; i++) if (q[i] != "") seen[q[i]] = 1
					for (i = 1; i <= n; i++) {
						if (q[i] == "") continue
						m = split(users[q[i]], u, " ")
						for (j = 1; j <= m; j++) if (!(u[j] in seen)) { seen[u[j]] = 1; q[++n] = u[j] }
					}
					for (p in seen) print p
				}' | sort)
	fi
fi

count=$(printf '%s\n' "$pkgs" | grep -c . || true)
echo "test-changed: $count package(s) since $base ($(git rev-parse --short "$from"))" >&2
if [ $list = 1 ]; then
	printf '%s\n' "$pkgs"
	exit 0
fi
# shellcheck disable=SC2086
exec go test -p "${P:-2}" -count=1 "$@" $pkgs
