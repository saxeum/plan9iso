#!/bin/sh
# ab.sh -- A/B the 9front LLM client with tools vs without.
#
# For each question we run orchat twice in the guest:
#   A  -noexec          : the model may not run tools (its calls become inert)
#   B  (default)        : the model may call run_rc / web_search
# and report answer size, tool usage and timing for each.
#
#	./ab.sh [-q 'question'] [-n rounds] [-d guestdir] [-o outdir]
#
# Questions come from a file: one per line (blank lines / # are skipped), or
# pass a single one with -q.  Default file: ab-questions.txt next to this script.
#
# Env: REV9_LOG (rev9ctl I/O log, shown in the Herdr pane), MODEL is read from
# the guest's $home/lib/private/env via orchat itself.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
CTL="$here/rev9ctl"
GUESTDIR=${GUESTDIR:-/usr/glenda/soper/gofun}
ROUNDS=${ROUNDS:-12}
OUTDIR=${OUTDIR:-/tmp/ab}
QF=
QFILE="$here/ab-questions.txt"

while getopts q:n:d:o:f: opt; do
	case $opt in
	q) QF=$OPTARG ;;
	n) ROUNDS=$OPTARG ;;
	d) GUESTDIR=$OPTARG ;;
	o) OUTDIR=$OPTARG ;;
	f) QFILE=$OPTARG ;;
	*) echo "usage: $0 [-q question] [-n rounds] [-d guestdir] [-o outdir] [-f qfile]" >&2; exit 2 ;;
	esac
done

# Build the question list: -q wins, else the file.
QLIST=$(mktemp)
if [ -n "$QF" ]; then
	printf '%s\n' "$QF" >"$QLIST"
elif [ -f "$QFILE" ]; then
	grep -v '^[[:space:]]*#' "$QFILE" | grep -v '^[[:space:]]*$' >"$QLIST"
else
	echo "no questions: pass -q or create $QFILE" >&2
	exit 2
fi

# Ensure the guest output dir exists, then ship the questions as q1..qN.
"$CTL" "mkdir -p $OUTDIR" >/dev/null 2>&1 || true
echo "== shipping questions to the guest ($OUTDIR) =="
n=0
while IFS= read -r q; do
	n=$((n + 1))
	# strip single quotes (rc quoting); good enough for our questions
	esc=$(printf '%s' "$q" | tr -d "'")
	"$CTL" "> $OUTDIR/q$n echo '"'"'$esc'"'"'" >/dev/null
done <"$QLIST"

run() { # run <label> <infile> <extra orchat flags...>
	label=$1; inf=$2; shift 2
	t0=$(date +%s)
	"$CTL" "cd $GUESTDIR; . \$home/lib/private/env; \
		./orchat $* -log $OUTDIR/$label.log < $inf > $OUTDIR/$label.out" >/dev/null
	t1=$(date +%s)
	echo "$label $((t1 - t0))s"
}

echo "== running ($ROUNDS rounds) =="
n=0
while IFS= read -r q; do
	n=$((n + 1))
	printf '  Q%d: %s\n' "$n" "$q"
	run "A$n" "$OUTDIR/q$n" -noexec
	run "B$n" "$OUTDIR/q$n" -noreasoning -rounds "$ROUNDS"
done <"$QLIST"

echo
echo "== summary (guest $OUTDIR) =="
# Per-run: answer bytes, and (for B) count of run_rc / web_search tool calls.
"$CTL" "cd $OUTDIR; for(f in A*.out B*.out) { echo -n \$f' ans-bytes='; wc -c < \$f }" 2>/dev/null
"$CTL" "cd $OUTDIR; for(f in B*.log) { echo -n \$f' run_rc='; grep -c 'tool run_rc' \$f; echo -n \$f' web_search='; grep -c 'tool web_search' \$f }" 2>/dev/null

echo
echo "Read answers:   $CTL 'cat $OUTDIR/B1.out'"
echo "Raw I/O pane:   tail -f \${REV9_LOG:-\$HOME/rev9io.log}"
rm -f "$QLIST"
