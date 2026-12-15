#!/bin/bash
# run_author.sh -- LEVEL 6: the agent as author.
#
# Levels 1-5 handed the harness a bash program that a human wrote.  Here the
# bash comes from an AGENT: an orchat worker in the guest is given only the
# GOAL, and must author the bash itself.  Everything downstream is unchanged --
# the authored bash still goes through posixrc (the boundary), still runs on the
# guest (the oracle), and is still checked against the goal.  Authorship is the
# one new variable; it is VERIFIED, never trusted.
#
# This is the level that closes the loop the whole project is about: an agent
# whose native competence is POSIX, thinking in bash, driving Plan 9 through a
# deterministic boundary.  Levels 1-5 tested the boundary.  This tests the
# AGENT, with the boundary held fixed.
#
#   ./author/run_author.sh author/goals/count_lines.spec [outdir]
#
# Env: POSIXRC, REV9CTL, SRVROOT, SRVPORT, MODEL, ROUNDS, KEEP=1.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
top=$(dirname "$here")
posixrc=${POSIXRC:-$top/posixrc}
[ -x "$posixrc" ] || ( cd "$top" && go build -o "$posixrc" ./cmd/posixrc )
export POSIXRC=$posixrc
ctl=${REV9CTL:-$top/../rev9ctl}
srvroot=${SRVROOT:-/home/george/soper/plan9iso/fonts}
srvport=${SRVPORT:-8099}
rounds=${ROUNDS:-6}
model=${MODEL:-}

# ---- keep the guest clock sane -------------------------------------------
# The guest's default timesync(8)s are mis-parameterised for QEMU:
# TIMESYNCARGS has -L (RTC holds LOCAL time) but QEMU is launched with
# `-rtc base=utc`, so they keep rewriting /dev/time ~10h slow.  TLS then fails
# with "certificate ... is not yet valid" and EVERY orchat round dies --
# silently, since we pipe the worker's stderr to a file.  Kill them all and
# start one in plain UTC mode, then set both clocks.  PIDs are gathered
# host-side so no tricky awk quoting is needed in rc.
guest_clock_fix() {
	local pids
	pids=$("$ctl" 'ps -a' 2>/dev/null | awk '/timesync/ {print $2}')
	for p in $pids; do "$ctl" "echo kill > /proc/$p/ctl" >/dev/null 2>&1 || true; done
	"$ctl" 'aux/timesync -r >[2]/dev/null &' >/dev/null 2>&1 || true
	local e
	e=$(date -u +%s)
	"$ctl" "echo $e > /dev/rtc; echo $e > /dev/time" >/dev/null 2>&1 || true
}

spec=${1:?usage: run_author.sh <goal.spec> [outdir]}
spec=$(cd "$(dirname "$spec")" && pwd)/$(basename "$spec")
out=${2:-$(mktemp -d)}; mkdir -p "$out"
name=$(basename "$spec" .spec)
gdir=/tmp/l6-$name

# ---- parse the spec -------------------------------------------------------
field() { sed -n "s/^$1: *//p" "$spec" | head -1; }

# A multi-line field: `key:` on its own line, then indented continuation lines
# (two spaces).  Used for seed (whose first line carries the filename and the
# rest are the body) and goal_text.
mlfield() { awk -v k="$1:" '
	$0 ~ "^"k { p=1; sub("^"k" *",""); if ($0!="") print; next }
	/^[a-z_]+:/ { p=0 }
	p { sub(/^  /,""); print }
' "$spec"; }
goal=$(mlfield goal_text)
seed_all=$(mlfield seed)
seedfile=$(printf '%s\n' "$seed_all" | head -1 | cut -d: -f1)
# body: everything after "seed: [file:]" on the first line, then the rest
seedbody=$(printf '%s\n' "$seed_all" | sed "1s/^[^:]*: *//" )
checkfile=$(field check_file)
checkwant=$(field check_expect)

echo "==============================================================================="
echo "author: $name   (rounds=$rounds)"
echo "==============================================================================="
echo "goal: $(printf '%s' "$goal" | tr '\n' ' ')"

# ---- 1. ask the agent to AUTHOR the bash ----------------------------------
# The prompt asks only for the script, between markers.  It must NOT let the
# guest's identity leak in: the agent has to write bash from the goal, as any
# POSIX author would, and let the BOUNDARY handle Plan 9 -- that is the whole
# method.  (That the author still *reasons* about Plan 9 unprompted is itself a
# finding -- it knows, and its priors win anyway.  See author/README.md.)
promptfile=$out/prompt.txt
{
	echo "You are an expert POSIX bash programmer on a Linux workstation."
	echo "Write a short, correct POSIX bash script (3-20 lines) that"
	echo "accomplishes this goal:"
	echo
	printf '%s\n' "$goal"
	echo
	echo "Output ONLY the script, between a line '===SCRIPT' and a line"
	echo "'===ENDSCRIPT'. No prose, no explanation, no markdown fence."
} > "$promptfile"
# The authoring agent must be a plain bash author.  orchat's DEFAULT system
# prompt tells the model it is on Plan 9 and to distrust bash priors -- which
# derails the very behaviour this level measures (author in POSIX, let the
# boundary translate).  Override it with a neutral one; this is the one place
# the harness must NOT let the guest's identity leak in.
# Neutral system prompt, passed inline: rc must see it as ONE argv word, so it
# goes in single quotes (it contains no single quotes itself).
sysprompt="You are an expert POSIX bash programmer on a Linux host with GNU coreutils. Reply with only the requested script; never ask clarifying questions."
cp "$promptfile" "$srvroot/$name.prompt.txt"
"$ctl" "mkdir -p $gdir" >/dev/null 2>&1 || true
"$ctl" "hget http://10.0.2.2:$srvport/$name.prompt.txt > $gdir/prompt.txt" >/dev/null 2>&1

echo
echo "----- authoring (orchat in the guest) -----"
echo "$rounds rounds; stdout/stderr -> $gdir in the guest"
guest_clock_fix
mflag=""
case "$model" in '') ;; *) mflag="-model $model";; esac
"$ctl" ". \$home/lib/private/env; cd $gdir; rm -f out.txt log.txt; cat prompt.txt | /usr/glenda/soper/gofun/orchat -system '$sysprompt' -rounds $rounds -noreasoning -noexec $mflag > $gdir/out.txt >[2] $gdir/log.txt &" >/dev/null 2>&1

# poll for completion
authored=""
for _ in $(seq 1 60); do
	sleep 5
	blob=$("$ctl" "cat $gdir/out.txt" 2>/dev/null || true)
	case "$blob" in *===ENDSCRIPT*) authored=$blob; break;; esac
done
if [ -z "$authored" ]; then
	echo "agent produced no ===ENDSCRIPT within the poll window; last output:"
	"$ctl" "tail -5 $gdir/log.txt" 2>/dev/null | sed 's/^/    /' || true
	if "$ctl" "cat $gdir/log.txt" 2>/dev/null | grep -q 'certificate'; then
		echo "  (TLS failure: the guest clock is off -- fix with /dev/rtc, see above)"
	fi
	echo "score: AUTHORING FAILED (no script)"
	exit 1
fi

# ---- 2. extract the bash --------------------------------------------------
bashsrc=$out/authored.bash
printf '%s\n' "$authored" | awk '/===SCRIPT/{p=1;next} /===ENDSCRIPT/{p=0} p' > "$bashsrc"
echo
echo "----- authored bash -----"
cat -n "$bashsrc"

# ---- 3. translate through the boundary ------------------------------------
echo
echo "----- posixrc (the boundary) -----"
rcsrc=$out/authored.rc
: > "$rcsrc"
# Translate the WHOLE script in one call: the translator's unit is a command
# line, but it handles a multi-statement file, and a construct that spans
# lines (a loop, a case, a continuation) must be seen whole or not at all.
# Line-by-line would silently mangle such constructs -- the exact failure mode
# this project exists to prevent.  Fail loud: any refusal refuses the script.
nline=$(grep -cve '^[[:space:]]*$' -e '^[[:space:]]*#' "$bashsrc" || true)
ntrans=0; nrefuse=0; nbypass=0
if out_rc=$("$posixrc" < "$bashsrc" 2>&1); then
	ntrans=$nline
	printf '%s\n' "$out_rc" > "$rcsrc"
	echo "  translated: whole script ($nline lines)"
else
	case "$out_rc" in refused:*) nrefuse=$nline;; *) nrefuse=-1;; esac
	printf '  REFUSED: %s\n' "$(printf '%s' "$out_rc" | sed 's/^refused: //')"
fi

# ---- 4. run on the guest, against the goal --------------------------------
echo
echo "----- run on the guest (the oracle) -----"
gwork=/tmp/l6run-$name
"$ctl" "rm -rf $gwork; mkdir -p $gwork" >/dev/null 2>&1
# seed the input file: one guest call, `echo` per line (first clobbers, rest
# append).  The guest has no printf; `echo` adds the newline each line needs.
if [ -n "$seedfile" ] && [ -n "$seedbody" ]; then
	seed_cmd=""
	first=1
	while IFS= read -r ln; do
		[ -n "$ln" ] || continue
		esc=$(printf '%s' "$ln" | sed "s/'/''/g")
		if [ $first = 1 ]; then
			seed_cmd="$seed_cmd echo '$esc' > $seedfile;"
			first=0
		else
			seed_cmd="$seed_cmd echo '$esc' >> $seedfile;"
		fi
	done <<EOF2
$seedbody
EOF2
	"$ctl" "cd $gwork; $seed_cmd" >/dev/null 2>&1 || true
fi
if [ "$ntrans" -gt 0 ]; then
	cp "$rcsrc" "$srvroot/$name.authored.rc"
	gout=$("$ctl" "cd $gwork; hget http://10.0.2.2:$srvport/$name.authored.rc > prog.rc; rc prog.rc; echo RC-DONE" 2>&1 || true)
	printf '%s\n' "$gout"
	got=$("$ctl" "cat $gwork/$checkfile" 2>&1 || echo '<missing>')
else
	echo "  (script refused by the boundary; not run)"
	gout=""; got="<refused>"
fi

# ---- 5. verdict -----------------------------------------------------------
echo
echo "----- verdict -----"
echo "goal check: $checkfile should contain [$checkwant]"
echo "            got [$got]"
v=PASS
case "$got" in *"$checkwant"*) ;; *) v=FAIL;; esac
case "$gout" in ''|*RC-DONE*) ;; *) v=FAIL; echo "(rc did not finish)";; esac
echo
echo "----- score: author/$name -----"
echo "axis8 authored bash translated : $ntrans lines ($nrefuse refused as a unit)"
echo "axis9 goal met under boundary  : $v"
echo "work dir: $out"
[ -n "${KEEP:-}" ] || rm -rf "$out"
