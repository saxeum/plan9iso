#!/bin/bash
# run_composes.sh -- run every compose case and print a one-line score each.
# A case whose wants expect a KNOWN collision is marked EXPECT-FAIL (its axis 7
# red is the point); everything else is expected green.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
for u in "$here"/*.sh; do
	base=$(basename "$u")
	case "$base" in run_compose.sh|run_composes.sh|gen_scale.sh) continue;; *.wants) continue;; esac
	[ -f "${u%.sh}.wants" ] || { echo "$base: (no wants -- skipped)"; continue; }
	out=$(mktemp -d)
	res=$("$here/run_compose.sh" "$u" "$out" 2>&1) || true
	a6=$(printf '%s\n' "$res" | sed -n 's/^axis6 batch-equivalent : //p' | tail -1)
	a7=$(printf '%s\n' "$res" | sed -n 's/^axis7 units-correct-in-batch : //p' | tail -1)
	case "$base" in collide.sh) verdict="EXPECT-FAIL a7=$a7";; *) verdict="a6=$a6 a7=$a7";; esac
	printf '%-18s %s\n' "$base" "$verdict"
	rm -rf "$out"
done
