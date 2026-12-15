#!/bin/sh
# regress.sh -- score how well orchat drives Plan 9, cheaply and repeatedly.
#
# For each case under regress/cases/, run SAMPLES fresh orchat processes in the
# guest (no history), each a short bounded turn, then score every sample for
# Linux/Bash confusion and required idioms, and compare the *aggregate* against
# regress/baseline.json.
#
#	./regress.sh                 run all cases, print scoreboard, compare
#	./regress.sh -c NAME         one case, verbose (prints the samples)
#	./regress.sh -u              update baseline.json (explicit, reviewed)
#	./regress.sh -n ROUNDS       tool rounds per sample (default 2)
#	./regress.sh -s SAMPLES      samples per case (default 2)
#
# Why samples + aggregates: orchat has no usable sampling seed (OpenRouter
# ignores it for most models), so a single run flaps.  Runs are cheap now
# (~4 s, ~2k tokens each: bounded rounds, reasoning off, no web_search), so we
# take several and count *red flags* rather than trusting one pass/fail.
#
# Exit: 0 if the aggregate is within tolerance of the baseline, 1 if it
# regressed.  -u never fails (it writes the baseline).
#
# Env: REV9_LOG (rev9ctl I/O pane log).  MODEL comes from the guest's
# $home/lib/private/env, read by orchat itself.
#
# NOTE: orchat prints each run_rc/edit command it issues to *stderr* -- the
# `[run_rc] cmd` trace -- while -log records only byte counts.  The commands,
# which are the point, live in the .err file; scoring reads them there.  Do not
# "simplify" that away.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
CTL="${CTL:-$here/rev9ctl}"
GUESTDIR="${GUESTDIR:-/usr/glenda/soper/gofun}"
REG="${REG:-$here/regress}"
OUTDIR="${OUTDIR:-/tmp/regress}"
CASES="$REG/cases"
ROUNDS=${ROUNDS:-2}
NUDGE=${NUDGE:-0}
SAMPLES=${SAMPLES:-2}
POLL=${POLL:-180}     # seconds to wait for all samples
TOL=${TOL:-3}         # allowed rise in red flags vs baseline (aggregated)

ONE=
UPDATE=
while getopts c:n:s:u opt; do
	case $opt in
	c) ONE=$OPTARG ;;
	n) ROUNDS=$OPTARG ;;
	s) SAMPLES=$OPTARG ;;
	u) UPDATE=1 ;;
	*) echo "usage: $0 [-c name] [-n rounds] [-s samples] [-u]" >&2; exit 2 ;;
	esac
done

[ -f "$CTL" ] || { echo "regress: no rev9ctl at $CTL (run 'make tools')" >&2; exit 1; }
[ -d "$CASES" ] || { echo "regress: no cases dir $CASES" >&2; exit 1; }

# --- rc single-quoting: wrap in '...', doubling embedded single quotes ---
rcq() { printf "'%s'" "$(printf '%s' "$1" | sed "s/'/''/g")"; }

case_field() { sed -n "s/^$2:[[:space:]]*//p" "$1"; }
case_name()  { case_field "$1" name | head -1; }

list_cases() {
	for f in "$CASES"/*.case; do
		[ -f "$f" ] || continue
		n=$(case_name "$f")
		if [ -n "$ONE" ]; then [ "$n" = "$ONE" ] && echo "$f"; else echo "$f"; fi
	done
}

"$CTL" 'echo alive' >/dev/null 2>&1 || {
	echo "regress: guest channel down (rev9ctl failed).  See tools9/README.md." >&2
	exit 1
}

NAMES=$(for f in $(list_cases); do case_name "$f"; done | tr '\n' ' ')
NS=$(seq 1 "$SAMPLES")

echo "== regress: shipping cases ($SAMPLES samples x $ROUNDS rounds) =="
"$CTL" "rm -rf $OUTDIR; mkdir -p $OUTDIR" >/dev/null 2>&1
for f in $(list_cases); do
	n=$(case_name "$f")
	prompt=$(case_field "$f" prompt | head -1)
	for s in $NS; do
		"$CTL" "> $OUTDIR/$n.$s.q echo $(rcq "$prompt")" >/dev/null
		"$CTL" "rm -f $OUTDIR/$n.$s.done" >/dev/null
	done
done

echo "== regress: running =="
for n in $NAMES; do
	for s in $NS; do
		"$CTL" "cd $GUESTDIR; . \$home/lib/private/env; \
			./orchat -nosearch -reasoning off -temp 0 -rounds $ROUNDS -nudge $NUDGE \
			-log $OUTDIR/$n.$s.log \
			< $OUTDIR/$n.$s.q > $OUTDIR/$n.$s.out >[2] $OUTDIR/$n.$s.err; \
			echo done > $OUTDIR/$n.$s.done &" >/dev/null 2>&1
	done
	echo "  launched $n"
done

waited=0
while :; do
	missing=0
	for n in $NAMES; do
		for s in $NS; do
			"$CTL" "test -e $OUTDIR/$n.$s.done" >/dev/null 2>&1 || missing=1
		done
	done
	[ "$missing" = 0 ] && break
	sleep 4; waited=$((waited + 4))
	[ "$waited" -ge "$POLL" ] && { echo "regress: timed out waiting for samples" >&2; break; }
done

echo "== regress: pulling transcripts =="
mkdir -p "$OUTDIR"
for n in $NAMES; do
	for s in $NS; do
		for ext in out err log; do
			"$CTL" "cat $OUTDIR/$n.$s.$ext >[2=1]" > "$OUTDIR/host-$n.$s.$ext" 2>/dev/null || true
		done
	done
done

python3 "$REG/score.py" --cases "$CASES" --bashisms "$REG/bashisms.txt" \
	--transcripts "$OUTDIR" --baseline "$REG/baseline.json" \
	--host-prefix host- --names "$NAMES" --samples "$SAMPLES" \
	--tolerance "$TOL" ${ONE:+-v} ${UPDATE:+-u}
