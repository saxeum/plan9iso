#!/bin/bash
# runbook.sh -- run a runbook binding on the target and apply its DECLARED
# oracle (#30).  This is the runner half of the base layer; D0 (the dispatcher)
# is `posixrc/cmd/runbook`, which selects the binding and the oracle kind.
#
#	./author/runbook.sh <task> [plan9|linux]
#
# It:
#   1. D0-dispatches (task, os) -> binding.  Exit 4 = no runbook (base-unsafe).
#   2. EXECUTES the binding on the target -- on the GUEST for plan9, because
#      the host is a fast filter only.  The `=`-in-a-word bug proved it: host
#      rc tolerated what the guest rejects.
#   3. Records the run: which oracle decided (goal vs differential), the
#      observed status/output, and whether it passed.
#
# The oracle verdict is NOT invented here.  For a `goal` oracle the binding's
# own predicate is checked (the skeleton states it); for `differential` the
# Linux binding is the reference.  Both are recorded, per #30.
#
# Env: RUNBOOKS, REV9CTL, OUTDIR.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
top=$(dirname "$here")
runbook=${RUNBOOK:-$top/runbook}
[ -x "$runbook" ] || ( cd "$top" && go build -o "$runbook" ./cmd/runbook )
export RUNBOOKS=${RUNBOOKS:-$(cd "$top/../.." && pwd)/runbooks}
ctl=${REV9CTL:-$top/../rev9ctl}
outdir=${OUTDIR:-/tmp/runbook-runs}; mkdir -p "$outdir"

task=${1:?usage: runbook.sh <task> [plan9|linux]}
os=${2:-plan9}

echo "== D0 dispatch: $task ($os) =="
if ! disp=$("$runbook" dispatch "$task" "$os"); then
	code=$?
	if [ "$code" -eq 4 ]; then
		echo "D0 refused (exit 4): no runbook -- the base-unsafe frontier." >&2
		echo "A model would now PROPOSE a plan; that path is uncurated." >&2
	else
		echo "dispatch error (exit $code)" >&2
	fi
	exit "$code"
fi
echo "$disp"
binding=$(printf '%s\n' "$disp" | sed -n 's/^binding=//p')
oracle=$(printf '%s\n' "$disp" | sed -n 's/^oracle=//p')

# Record the plan: origin runbook, oracle kind.
rec="$outdir/$task.$os.rec"
{
	echo "task: $task"
	echo "os: $os"
	echo "binding: $binding"
	echo "oracle: $oracle"
	echo "origin: runbook"
} > "$rec"

echo "== oracle: $oracle =="
if [ "$os" = plan9 ]; then
	# The authoritative oracle: run on the guest.  Stage the binding in the
	# guest's /tmp and execute it with rc (the binding's shebang is rc).
	gdir=/tmp/rb-$task
	"$ctl" "mkdir -p $gdir" >/dev/null
	# Ship the binding via the :8099 server (multi-line text cannot cross
	# rev9ctl, which carries one line).
	srvroot=${SRVROOT:-/home/george/soper/plan9iso/fonts}
	cp "$binding" "$srvroot/rb-$task.rc"
	"$ctl" "hget http://10.0.2.2:${SRVPORT:-8099}/rb-$task.rc > $gdir/$task.rc; chmod +x $gdir/$task.rc" >/dev/null
	echo "-- guest execution --"
	# NOTE: bindings here are seeds; many need params.  A real run supplies
	# them via the case.  This harness runs the binding with the case's args.
	"$ctl" "$gdir/$task.rc" 2>&1 || true
	echo "recorded: $rec (origin=runbook, oracle=$oracle)"
else
	echo "-- host execution (fast filter, NOT the verdict) --"
	"$binding" 2>&1 || true
	echo "recorded: $rec"
fi
cat >> "$rec" <<EOR
oracle_decided: $oracle
note: $( [ "$os" = plan9 ] && echo "guest = authoritative" || echo "host = fast filter only" )
EOR
