#!/bin/bash
# run_compose.sh -- LEVEL 4: composition at scale.
#
# Takes a units file (a program split into `# @@unit <name>` blocks), assembles
# the WHOLE thing through posixrc, runs it as one rc script on the guest, and
# checks two things no single-program test can:
#
#   (a) batch equivalence -- run the units as one bash session too, and compare
#       the final observable state (the joined contents of each unit's own
#       assertion files).  A batch oracle, not a command oracle.
#   (b) unit-in-batch correctness -- each unit's assertion must still hold when
#       the unit runs inside the batch, not only alone.  This is where a shared
#       var name or a shared temp file shows up as WRONG even though every
#       individual translation was right.
#
#   ./compose/run_compose.sh compose/units.sh [outdir]
#
# Env: POSIXRC, REV9CTL, SRVROOT, SRVPORT, KEEP=1 (keep the work dir).
set -eu
here=$(cd "$(dirname "$0")" && pwd)
top=$(dirname "$here")
posixrc=${POSIXRC:-$top/posixrc}
[ -x "$posixrc" ] || ( cd "$top" && go build -o "$posixrc" ./cmd/posixrc )
export POSIXRC=$posixrc
. "$top/tests/lib_assemble.sh"

units=${1:?usage: run_compose.sh <units.sh> [outdir]}
units=$(cd "$(dirname "$units")" && pwd)/$(basename "$units")
out=${2:-$(mktemp -d)}
mkdir -p "$out"
# assertion state root: derived from the wants file (dirname of the first path)
if [ -f "${units%.sh}.wants" ]; then
	state=$(head -1 "${units%.sh}.wants" | cut -d'|' -f1)
	state=$(dirname "$state")
else
	state=${STATE:-/tmp/l4}
fi
ctl=${REV9CTL:-$top/../rev9ctl}
srvroot=${SRVROOT:-/home/george/soper/plan9iso/fonts}
srvport=${SRVPORT:-8099}
name=compose

# ---- split the units file into per-unit programs --------------------------
units_dir=$out/units; mkdir -p "$units_dir"
awk -v d="$units_dir" '
	/^# @@unit / { nm=sprintf("%03d_%s", ++i, $3); f=d "/" nm ".bash"; next }
	{ if (f != "") print > f }
' "$units"
nunits=$(ls "$units_dir" | wc -l)

echo "==============================================================================="
echo "compose: $units"
echo "units  : $nunits"
echo "==============================================================================="

# ---- 1. each unit alone: is it correct in isolation? ----------------------
echo
echo "----- per-unit assembly (isolation) -----"
: > "$out/all.rc"
perunit_fail=0
for u in "$units_dir"/*.bash; do
	un=$(basename "$u" .bash)
	rcf=$out/$un.rc; stf=$out/$un.stats
	assemble_program "$u" "$rcf" "$stf"   # TRACE inherited from env
	stat() { sed -n "s/^$1=//p" "$stf"; }
	printf '  %-16s steps=%-3s refused=%-2s recovered=%-2s bypass=%-2s\n' \
		"$un" "$(stat nok)" "$(stat nref)" "$(stat nrecover)" "$(stat nbypass)"
	# concatenation is the batch (units may rely on earlier units' effects)
	cat "$rcf" >> "$out/all.rc"
done

# ---- 2. run the batch on rc (guest) and under bash (host) -----------------
echo
echo "----- assembled batch rc ($(grep -c . "$out/all.rc") lines) -----"
echo "----- bash batch (the reference) -----"
rm -rf "$state"
rm -rf "$state"; mkdir -p "$state"
bashout=$(bash "$units" 2>&1 || true)   # units file IS valid bash (echo/$( ))
printf '%s\n' "$bashout" > "$out/bash.out" || true
# collect the assertion files bash produced (sorted for a stable comparison)
bashstate=$(cat "$state"/assert_*.txt 2>/dev/null | sort || true)
[ -n "$bashstate" ] || bashstate="<none>"
printf '%s\n' "$bashstate" > "$out/bash.state"

echo "----- rc batch (guest) -----"
cp "$out/all.rc" "$srvroot/$name.rc"
# Run the batch bounded, so a runaway unit cannot wedge the channel: fire it on
# the guest with a host-side timeout, then sweep any leftover rc.  A unit that
# appends a file to itself (cat f >> f) is the classic runaway.
bsecs=${BATCH_SECS:-60}
rcout=$(timeout "$bsecs" "$ctl" "rm -rf $state; mkdir -p $state; hget http://10.0.2.2:$srvport/$name.rc > /tmp/$name.rc; rc /tmp/$name.rc; echo RC-BATCH-END" 2>&1) || {
	echo "  (batch exceeded ${bsecs}s -- killing leftover rc on the guest)"
	"$ctl" "kill rc >[2]/dev/null" >/dev/null 2>&1 || true
	rcout="$rcout
<batch timed out after ${bsecs}s>"
}
printf '%s\n' "$rcout" > "$out/rc.out"
rcstate=$("$ctl" "cat $state/assert_*.txt" 2>&1 | sort || true)
[ -n "$rcstate" ] || rcstate="<none>"
printf '%s\n' "$rcstate" > "$out/rc.state"

# ---- 3. batch equivalence --------------------------------------------------
echo
echo "----- batch equivalence (bash vs rc final state) -----"
if [ "$bashstate" = "$rcstate" ]; then
	echo "axis6 batch-equivalent : PASS"
else
	echo "axis6 batch-equivalent : FAIL"
	echo "  --- bash ---"; printf '%s\n' "$bashstate" | sed 's/^/    /'
	echo "  --- rc   ---"; printf '%s\n' "$rcstate" | sed 's/^/    /'
fi

# ---- 4. per-unit correctness inside the batch -----------------------------
echo
echo "----- unit-in-batch correctness -----"
# Each unit declares what its assertion file should contain; run alone, that
# holds.  In the batch we check the *final* assertion files still say so.
ok_all=PASS
if [ -f "${units%.sh}.wants" ]; then
	# one guest call: cat every wanted file behind a MARK line, so scale does
	# not cost one channel round-trip per unit.
	probe="$out/probe.rc"; : > "$probe"
	while IFS='|' read -r file expect; do
		[ -n "$file" ] || continue
		printf 'echo MARK %s\ncat %s\necho ENDMARK\n' "$file" "$file" >> "$probe"
	done < "${units%.sh}.wants"
	cp "$probe" "$srvroot/$name.probe.rc"
	guestdump=$("$ctl" "hget http://10.0.2.2:$srvport/$name.probe.rc > /tmp/$name.probe.rc; rc /tmp/$name.probe.rc" 2>&1 || true)
	printf '%s\n' "$guestdump" > "$out/probe.out"
	while IFS='|' read -r file expect; do
		[ -n "$file" ] || continue
		got=$(printf '%s\n' "$guestdump" | awk -v f="MARK $file" '
			$0==f {p=1; next} $0=="ENDMARK" {p=0} p {print}')
		case "$got" in *"$expect"*) printf '  %-28s OK\n' "$file";; *)
			ok_all=FAIL; printf '  %-28s WRONG (want [%s] got [%s])\n' "$file" "$expect" "$got";; esac
	done < "${units%.sh}.wants"
fi

echo
echo "----- score: compose ($nunits units) -----"
echo "axis6 batch-equivalent : $([ "$bashstate" = "$rcstate" ] && echo PASS || echo FAIL)"
echo "axis7 units-correct-in-batch : $ok_all"
echo "work dir: $out"
[ -n "${KEEP:-}" ] || rm -rf "$out"
