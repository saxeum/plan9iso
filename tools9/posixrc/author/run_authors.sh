#!/bin/bash
# run_authors.sh -- run every goal in goals/ through the LEVEL 6 author harness
# and print a one-line score each.  See run_author.sh for the level itself.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
for spec in "$here"/goals/*.spec; do
	name=$(basename "$spec" .spec)
	out=$(mktemp -d)
	res=$("$here/run_author.sh" "$spec" "$out" 2>&1) || true
	a8=$(printf '%s\n' "$res" | sed -n 's/^axis8 authored bash translated : //p' | tail -1)
	a9=$(printf '%s\n' "$res" | sed -n 's/^axis9 goal met under boundary  : //p' | tail -1)
	# the boundary's reason, if it refused the whole script
	ref=$(printf '%s\n' "$res" | sed -n 's/^  REFUSED: //p' | tail -1)
	note=${ref:-$(printf '%s\n' "$a8" | grep -o '[0-9]* refused' || true)}
	printf '%-14s a9=%-4s a8=%-12s %s\n' "$name" "${a9:-?}" "${a8:-?}" "$note"
	rm -rf "$out"
done
