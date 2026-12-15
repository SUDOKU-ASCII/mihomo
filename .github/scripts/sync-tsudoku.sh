#!/usr/bin/env bash
# sync-tsudoku.sh [REF]
#
# Brings transport/sudoku/tsudoku/{sudoku,session,mux,httpht} up to REF of the
# upstream tsudoku repository, sudoku v2 (default: its default branch;
# "latest-tag": its highest version tag, a release candidate below its
# release). Each file is merged three ways: the upstream file at the recorded
# commit is the base, ours keeps the local changes for Go 1.20 and
# mihomo, and upstream at REF brings the new changes. Both upstream
# versions get the same mechanical rewrites first (import paths, modules,
# Go 1.21+ syntax), so that only real upstream changes reach the merge.
#
# Exits 0 when up to date or merged (the tree is changed, not committed),
# 1 on conflicts or errors, leaving the tree as it was. TSUDOKU_TOKEN, if
# set, is a token that may read the repository, which is private.
set -euo pipefail

ROOT=$(git rev-parse --show-toplevel)
DEST=transport/sudoku/tsudoku
PKGS=(sudoku session mux httpht)
REPO=${TSUDOKU_REPO:-https://github.com/SUDOKU-ASCII/tsudoku.git}
REF=${1:-HEAD}
cd "$ROOT"

BASE=$(sed -n 's/^commit: //p' "$DEST/UPSTREAM")
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
auth=()
if [ -n "${TSUDOKU_TOKEN:-}" ]; then
	auth=(-c "http.https://github.com/.extraheader=AUTHORIZATION: basic $(printf 'x-access-token:%s' "$TSUDOKU_TOKEN" | base64 | tr -d '\n')")
fi
git "${auth[@]}" clone -q "$REPO" "$tmp/up"
if [ "$REF" = latest-tag ]; then
	REF=$(git -C "$tmp/up" -c versionsort.suffix=- tag --list 'v*' --sort=-v:refname | head -n1)
	[ -n "$REF" ] || { echo "no upstream tags" >&2; exit 1; }
fi
NEW=$(git -C "$tmp/up" rev-parse "$REF^{commit}")
TAG=$(git -C "$tmp/up" describe --tags --exact-match "$NEW" 2>/dev/null || true)
if [ "$NEW" = "$BASE" ] && [ "$TAG" = "$(sed -n 's/^tag: //p' "$DEST/UPSTREAM")" ]; then
	echo "tsudoku: up to date at $NEW"
	exit 0
fi
echo "tsudoku: $BASE -> $NEW ($REF)"

# rewrite applies to an upstream tree what every synced file needs.
rewrite() {
	find "$1" -name '*.go' -print0 | xargs -0 perl -pi -e '
		s#github.com/SUDOKU-ASCII/tsudoku/#github.com/metacubex/mihomo/transport/sudoku/tsudoku/#g;
		s#github.com/sagernet/quic-go#github.com/metacubex/quic-go#g;
		s#^(\t)"math/rand/v2"$#$1rand "github.com/metacubex/randv2"#;
		s#^(\t\w+ )"math/rand/v2"$#$1"github.com/metacubex/randv2"#;
		s#^(\t(?:\w+ )?)"net/http/httptest"$#$1"github.com/metacubex/http/httptest"#;
		s#^(\t(?:\w+ )?)"net/http"$#$1"github.com/metacubex/http"#;
		s#^(\t(?:\w+ )?)"crypto/tls"$#$1"github.com/metacubex/tls"#;
		s#^(\t(?:\w+ )?)"crypto/sha3"$#$1"golang.org/x/crypto/sha3"#;
		s#sha3\.NewSHAKE256\(\)#sha3.NewShake256()#g;
		s#^(\s*for (\w+) := )range (\d+) \{#${1}0; $2 < $3; $2++ {#;
		s#^(\s*for range )(\d+) \{#${1}make([]struct{}, $2) {#;
	'
	# Go 1.21's "slices" is golang.org/x/exp/slices, imported apart from the
	# standard library.
	find "$1" -name '*.go' -print0 | xargs -0 perl -0pi -e '
		s#^\t"slices"\n((?:\t[^\n]*\n|\n)*?)\)#$1\n\t"golang.org/x/exp/slices"\n)#m;
	'
}

export_tree() { # commit dir
	mkdir -p "$2"
	for p in "${PKGS[@]}"; do
		if git -C "$tmp/up" cat-file -e "$1:$p" 2>/dev/null; then
			git -C "$tmp/up" archive "$1" "$p" | tar -x -C "$2"
		fi
	done
	rewrite "$2"
}
export_tree "$BASE" "$tmp/base"
export_tree "$NEW" "$tmp/new"

cp -R "$DEST" "$tmp/ours.orig"
conflicts=()
files=$(cd "$tmp" && { find base new -type f -name '*.go'; } | sed 's#^[a-z]*/##' | sort -u)
for f in $files; do
	b=$tmp/base/$f n=$tmp/new/$f o=$DEST/$f
	if [ -f "$b" ] && [ -f "$n" ]; then
		[ -f "$o" ] || continue # removed here on purpose
		git merge-file -q -L ours -L base -L upstream "$o" "$b" "$n" || conflicts+=("$f")
	elif [ -f "$n" ]; then # added upstream
		if [ -f "$o" ]; then
			git merge-file -q -L ours -L base -L upstream "$o" /dev/null "$n" || conflicts+=("$f")
		else
			mkdir -p "$(dirname "$o")"
			cp "$n" "$o"
		fi
	elif [ -f "$o" ]; then # removed upstream
		if cmp -s "$o" "$b"; then
			rm "$o"
		else
			conflicts+=("$f (removed upstream, changed here)")
		fi
	fi
done

if [ ${#conflicts[@]} -gt 0 ]; then
	rm -rf "$DEST"
	cp -R "$tmp/ours.orig" "$DEST"
	echo "tsudoku: conflicts with upstream $NEW:" >&2
	printf '  %s\n' "${conflicts[@]}" >&2
	exit 1
fi

{
	grep -Ev '^(commit|tag): ' "$DEST/UPSTREAM"
	echo "commit: $NEW"
	if [ -n "$TAG" ]; then echo "tag: $TAG"; fi
} > "$tmp/UPSTREAM"
cp "$tmp/UPSTREAM" "$DEST/UPSTREAM"
gofmt -w "$DEST"
echo "tsudoku: merged $NEW"
