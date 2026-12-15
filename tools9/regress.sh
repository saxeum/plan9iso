#!/bin/sh
# regress.sh -- score orchat's Plan 9 correctness against a committed baseline.
#
# For each case under regress/cases/, run a *fresh* orchat process in the guest
# (no history), capture the answer (.out), the commands it issued (.err) and the
# -log transcript, then score them for Linux/Bash confusion and compare against
# regress/baseline.json.
#
#	./regress.sh                 run all cases, print scoreboard, compare
#	./regress.sh -c NAME         one case, verbose (prints the transcript)
#	./regress.sh -u              update baseline.json (explicit, reviewed)
#	./regress.sh -n ROUNDS       tool rounds per case (default 12)
#
# Exit: 0 if score >= baseline, 1 if any case regressed (or a case failed when
# the baseline had it passing).  -u never fails on regression (it writes it).
#
# Env: REV9_LOG (rev9ctl I/O pane log).  MODEL is read in the guest from
# $home/lib/private/env by orchat itself.
#
# NOTE: orchat prints the command it runs for each run_rc call to *stderr*, not
# to -log (which records only `tool run_rc result=N bytes`).  So the commands
# live in the .err file; scoring reads it.  Do not "simplify" that away.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
CTL="${CTL:-$here/rev9ctl}"
GUESTDIR="${GUESTDIR:-/usr/glenda/soper/gofun}"
REG="${REG:-$here/regress}"
OUTDIR="${OUTDIR:-/tmp/regress}"
CASES="$REG/cases"
ROUNDS=${ROUNDS:-12}
ONE=
UPDATE=
POLL=${POLL:-240}   # seconds to wait for all cases
TOL=${TOL:-1}        # allowed score drop vs baseline (model is non-deterministic)

while getopts c:n:u opt; do
	case $opt in
	c) ONE=$OPTARG ;;
	n) ROUNDS=$OPTARG ;;
	u) UPDATE=1 ;;
	*) echo "usage: $0 [-c name] [-n rounds] [-u]" >&2; exit 2 ;;
	esac
done

[ -f "$CTL" ] || { echo "regress: no rev9ctl at $CTL (run 'make tools')" >&2; exit 1; }
[ -d "$CASES" ] || { echo "regress: no cases dir $CASES" >&2; exit 1; }

# --- rc single-quoting: wrap in '...', doubling embedded single quotes ---
rcq() { printf "'%s'" "$(printf '%s' "$1" | sed "s/'/''/g")"; }

# case_field <file> <field>   -> the (multi-)value(s), one per line
case_field() {
	sed -n "s/^$2:[[:space:]]*//p" "$1"
}
case_name() { case_field "$1" name | head -1; }

list_cases() {
	for f in "$CASES"/*.case; do
		[ -f "$f" ] || continue
		n=$(case_name "$f")
		if [ -n "$ONE" ]; then [ "$n" = "$ONE" ] && echo "$f"; else echo "$f"; fi
	done
}

# Verify the channel before doing anything.
"$CTL" 'echo alive' >/dev/null 2>&1 || {
	echo "regress: guest channel down (rev9ctl failed).  See tools9/README.md." >&2
	exit 1
}

echo "== regress: shipping cases to the guest ($OUTDIR) =="
"$CTL" "rm -rf $OUTDIR; mkdir -p $OUTDIR" >/dev/null 2>&1

NAMES=
for f in $(list_cases); do
	n=$(case_name "$f")
	NAMES="$NAMES $n"
	p=$(case_field "$f" prompt | head -1)
	"$CTL" "> $OUTDIR/$n.q echo $(rcq "$p")" >/dev/null
	"$CTL" "rm -f $OUTDIR/$n.done" >/dev/null
done

echo "== regress: running ($ROUNDS rounds each, fresh process per case) =="
# Launch each case detached; a turn outlasts the 60s rev9 command timeout, so
# we poll for the .done markers rather than block on the channel.
for n in $NAMES; do
	"$CTL" "cd $GUESTDIR; . \$home/lib/private/env; \
		./orchat -noreasoning -rounds $ROUNDS -log $OUTDIR/$n.log \
		< $OUTDIR/$n.q > $OUTDIR/$n.out >[2] $OUTDIR/$n.err; \
		echo done > $OUTDIR/$n.done &" >/dev/null 2>&1
	echo "  launched $n"
done

waited=0
while :; do
	missing=0
	for n in $NAMES; do
		"$CTL" "test -e $OUTDIR/$n.done" >/dev/null 2>&1 || missing=1
	done
	[ "$missing" = 0 ] && break
	sleep 5; waited=$((waited + 5))
	[ "$waited" -ge "$POLL" ] && { echo "regress: timed out waiting for cases" >&2; break; }
done

echo "== regress: pulling transcripts =="
mkdir -p "$OUTDIR"
for n in $NAMES; do
	for ext in out err log; do
		"$CTL" "cat $OUTDIR/$n.$ext >[2=1]" > "$OUTDIR/host-$n.$ext" 2>/dev/null || true
	done
done

# --- score ---
python3 "$REG/score.py" --cases "$CASES" --bashisms "$REG/bashisms.txt" \
	--transcripts "$OUTDIR" --baseline "$REG/baseline.json" \
	--host-prefix host- --names "$NAMES" --tolerance "$TOL" \
	${ONE:+-v} ${UPDATE:+-u}
