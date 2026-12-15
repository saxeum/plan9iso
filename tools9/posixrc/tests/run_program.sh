#!/bin/bash
# run_program.sh -- drive a COMPLEX bash program *through* posixrc and run the
# assembled rc for real, logging the full transcript per step.
#
#   ./tests/run_program.sh programs/08_accumulate.bash
#
# The program is a list of POSIX/bash *steps*, one per line.  Each step is fed
# to posixrc.  If it translates, the rc is appended.  If posixrc refuses, the
# step's recovery is looked up:
#
#     ### BASH: <rephrased bash>   rephrase into the subset, then translate
#     ### RC:   <hand-written rc>  fall back to native rc (a BYPASS)
#     ### DIVERGE: <reason>        translates right, plan meaning differs
#
# The assembly itself lives in lib_assemble.sh (shared with compose.sh, level 4).
# The assembled rc then runs under a real rc (the guest via rev9ctl, or host
# plan9port with RC=host), and the program's own output proves it worked.
#
# Scores five axes per program:
#   (1) ran correctly?   (2) refusals & recovery success
#   (3) distinct constructs crossed   (4) translator bypasses (native rc)
#   (5) right-fibers-wrong-base (declared `### DIVERGE:` or auto on a
#       translated-everything-yet-failed program).
#
# Env: POSIXRC, RC=host (run on plan9port rc), REV9CTL, BOTH=1 (also run on the
#      other target and report host-vs-guest divergence).
set -eu
here=$(cd "$(dirname "$0")" && pwd)
top=$(dirname "$here")
posixrc=${POSIXRC:-$top/posixrc}
[ -x "$posixrc" ] || ( cd "$top" && go build -o "$posixrc" ./cmd/posixrc )
export POSIXRC=$posixrc
. "$here/lib_assemble.sh"
prog=${1:?usage: run_program.sh <program.bash>}
prog=$(cd "$(dirname "$prog")" && pwd)/$(basename "$prog")
name=$(basename "$prog" .bash)

work=$(mktemp -d); trap 'rm -rf "$work"' EXIT
gwork=/tmp/prog_$name
assembled=$work/prog.rc
stats=$work/stats
ctl=${REV9CTL:-$top/../rev9ctl}
srvroot=${SRVROOT:-/home/george/soper/plan9iso/fonts}
srvport=${SRVPORT:-8099}
hostrc=${PLAN9:-/usr/lib/plan9}/bin/rc

run_host()   { ( cd "$work" && "$hostrc" < "$1" ) 2>&1; }
run_guest()  {
	local f=$1
	"$ctl" "mkdir -p $gwork" >/dev/null 2>&1 || true
	cp "$f" "$srvroot/$name.rc" 2>/dev/null || { echo "run_program: cannot stage $f" >&2; return 1; }
	"$ctl" "hget http://10.0.2.2:$srvport/$name.rc > $gwork/prog.rc; rc $gwork/prog.rc" 2>&1
}
mode=${RC:-guest}
if [ "$mode" = host ]; then rcrun=run_host; else rcrun=run_guest; fi

echo "==============================================================================="
echo "program: $name   (mode: $mode)"
echo "source : $prog"
echo "==============================================================================="

# assemble with a live transcript
TRACE=1 assemble_program "$prog" "$assembled" "$stats"
# parse the stats (do NOT source: `constructs` holds bare words)
stat() { sed -n "s/^$1=//p" "$stats"; }
nok=$(stat nok); nref=$(stat nref); nrecover=$(stat nrecover)
nbypass=$(stat nbypass); ndiverge=$(stat ndiverge); constructs=$(stat constructs)

echo
echo "----- assembled rc ($(grep -c . "$assembled" 2>/dev/null || echo 0) lines) -----"
cat -n "$assembled"
echo "----- run -----"
out=$("$rcrun" "$assembled" || true)
printf '%s\n' "$out"

expfile="${prog%.bash}.expect"
ok=PASS
if [ -f "$expfile" ]; then
	while IFS= read -r want; do
		[ -n "$want" ] || continue
		case "$out" in *"$want"*) ;; *) ok=FAIL; echo "MISSING expected: $want";; esac
	done < "$expfile"
fi

hv=""
if [ -n "${BOTH:-}" ]; then
	other=""
	if [ "$mode" = host ]; then other=$(run_guest "$assembled" || true); else other=$(run_host "$assembled" || true); fi
	norm() { printf '%s' "$1" | sed -E 's/[0-9]{4,}/PID/g'; }
	if [ "$(norm "$other")" = "$(norm "$out")" ]; then hv="same"; else hv="DIFFER"; fi
	echo
	echo "----- host-vs-guest: $hv -----"
	[ "$hv" = DIFFER ] && { echo "  (the other target said:)"; printf '%s\n' "$other" | sed 's/^/    /'; }
fi

auto5=0
if [ "$ok" = FAIL ] && [ "$nref" = 0 ] && [ "$nbypass" = 0 ]; then
	auto5=1
	echo "plan-level failure: every step translated, yet the program failed -- the base, not the fibers"
fi

echo
echo "----- score: $name -----"
echo "axis1 ran-correctly : $ok"
echo "axis2 refusals      : $nref (recovered $nrecover)"
echo "axis3 constructs    : $(echo $constructs | wc -w) distinct:$constructs"
echo "axis4 translator bypasses (native rc): $nbypass"
echo "axis5 plan-divergences (right fibers, wrong base): $((ndiverge + auto5)) (declared $ndiverge, auto $auto5)"
