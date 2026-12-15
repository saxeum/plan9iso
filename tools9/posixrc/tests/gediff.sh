#!/bin/sh
# gediff.sh -- GENERATED differential test (#26, L7).
#
# The hand-written corpora (flex.corpus, programs/) are a fixed sample.  This is
# the *measured* one: `cmd/gencorpus` emits seeded, random, VALID POSIX
# sequences whose bash<->rc equivalence is DECIDABLE by construction (the Csmith
# rule -- see gencorpus's doc).  For each sequence we run it under host bash and
# the translated rc on the 9front GUEST, and compare the result.
#
#   ./tests/gediff.sh [-n N] [-seed S] [-v]
#
# A divergence here is a REAL translator bug, because equivalence was decidable
# by construction.  Where the two systems differ for a reason that is NOT the
# translator -- formatting the generator does not model -- we NORMALISE (see
# `normalise`), and say so; we never count a normalisation as a bug.
#
# Requires a live guest (REV9CTL) and a built host CLI.  Skips (exit 0) if the
# guest channel is down, so it is safe to run anywhere.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
top=$(dirname "$here")
bin=${POSIXRC:-$top/posixrc}
[ -x "$bin" ] || ( cd "$top" && go build -o "$bin" ./cmd/posixrc )
gen=${GENCORPUS:-$top/gencorpus}
[ -x "$gen" ] || ( cd "$top" && go build -o "$gen" ./cmd/gencorpus )
ctl=${REV9CTL:-$top/../rev9ctl}
gdir=${GDIR:-/tmp/gediff}

N=40; SEED=1; V=
while [ $# -gt 0 ]; do
	case $1 in
	-n)     N=$2; shift 2 ;;
	-seed)  SEED=$2; shift 2 ;;
	-v)     V=-v; shift ;;
	*) echo "usage: $0 [-n N] [-seed S] [-v]" >&2; exit 2 ;;
	esac
done

[ -x "$ctl" ] || { echo "gediff: no rev9ctl at $ctl"; exit 0; }
"$ctl" 'echo alive' >/dev/null 2>&1 || { echo "gediff: SKIP: guest channel down"; exit 0; }

sandbox=$(mktemp -d); trap 'rm -rf "$sandbox"' EXIT
# Stage the read files with identical contents on host and guest.
stage() { # $1 = dir
	printf 'bravo\nalpha\nx\n' > "$1/f1.txt"
	printf 'alpha\none two three\n' > "$1/f2.txt"
}
stage "$sandbox"
rcq() { printf "'%s'" "$(printf '%s' "$1" | sed "s/'/''/g")"; }
"$ctl" "rm -rf $gdir; mkdir -p $gdir" >/dev/null 2>&1
seq1=$(rcq 'bravo'); seq2=$(rcq 'alpha'); seq3=$(rcq 'x')
seqa=$(rcq 'alpha'); seqb=$(rcq 'one two three')
"$ctl" "cd $gdir; echo $seq1 > f1.txt; echo $seq2 >> f1.txt; echo $seq3 >> f1.txt; echo $seqa > f2.txt; echo $seqb >> f2.txt" >/dev/null 2>&1

# normalise: trim TRAILING whitespace on each line and drop a trailing newline --
# exactly the oracle's rule (internal/oracle/oracle.go:norm), so this standalone
# harness judges by the same standard.  NB: the generator excludes `wc`
# precisely because 9front pads its counts ("      4") where GNU does not, and
# trailing-only trimming does NOT absorb leading padding -- so wc is out of the
# decidable set, not normalised away.
normalise() { sed 's/[[:space:]]*$//' | sed -e :a -e '/^\n*$/{$d;N;ba' -e '}'; }

corpus="$sandbox/corpus"
"$gen" -n "$N" -seed "$SEED" > "$corpus"
total=$(wc -l < "$corpus" | tr -d ' ')

agree=0; differ=0; refused=0; error=0
printf '%-52s %-6s %s\n' "SEQUENCE" "STATE" "RESULT"
printf -- '--------------------------------------------------------------------------------\n'
while IFS= read -r line; do
	case "$line" in ''|\#*) continue ;; esac
	# translate (status-protected: posixrc exits 3 on a refusal)
	trans=$("$bin" "$line" 2>&1) && tst=0 || tst=$?
	if [ "$tst" = 3 ]; then
		refused=$((refused+1))
		printf '%-52s %-6s %s\n' "$line" "REF" "$trans"
		continue
	fi
	if [ "$tst" != 0 ]; then
		error=$((error+1))
		printf '%-52s %-6s %s\n' "$line" "ERR" "$trans"
		continue
	fi
	# bash on host: emit the exit marker FIRST, then combined output
	bout=$( { cd "$sandbox" && bash -c "$line" </dev/null >bo 2>&1; echo "|exit=$?"; cat bo; } || true )
	# rc on the guest: same shape -- marker first (rc's && / ||), then output.
	# NB: a bare '=' or '$status' in the wrapper is rc syntax error; the marker
	# goes through &&/|| so rc's own status drives it.
	# A translation may be several rc statements (posixrc emits one per line);
	# rev9ctl carries a single line, so fold them with ';' (rc's sequencing).
	# Safe here because the generator emits only top-level statements -- no
	# line ends in a continuation operator.
	trans1=$(printf '%s' "$trans" | tr '\n' ';')
	rout=$( { "$ctl" "cd $gdir; rc -c $(rcq "$trans1") >o.txt >[2=1] </dev/null && echo '|exit=0' || echo '|exit=1'; cat o.txt" 2>&1; } || true )
	bn=$(printf '%s' "$bout" | normalise)
	rn=$(printf '%s' "$rout" | normalise)
	if [ "$bn" = "$rn" ]; then
		agree=$((agree+1))
		[ "$V" = -v ] && printf '%-52s %-6s %s\n' "$line" "ok" "$trans"
	else
		differ=$((differ+1))
		printf '%-52s %-6s\n' "$line" "DIFF"
		printf '      rc    : %s\n' "$trans"
		printf '      bash  = %s\n' "$(printf '%s' "$bn" | tr '\n' '|')"
		printf '      rc    = %s\n' "$(printf '%s' "$rn" | tr '\n' '|')"
	fi
done < "$corpus"
printf -- '--------------------------------------------------------------------------------\n'
printf 'total=%d  agree=%d  differ=%d  refused=%d  errored=%d\n' "$total" "$agree" "$differ" "$refused" "$error"
[ "$differ" = 0 ]
