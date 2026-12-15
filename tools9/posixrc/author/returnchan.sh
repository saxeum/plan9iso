#!/bin/bash
# returnchan.sh -- LEVEL 7: the RETURN CHANNEL, in the loop (#31).
#
# The L6 harness (run_author.sh) is one-shot: it authors bash, translates with
# D, runs on the guest, and reports.  When the goal FAILS it stops -- a human
# then reads the rc error and hand-corrects, the "paste-back spiral".
#
# This script closes the loop the pivot way:
#
#   author bash -> D -> rc -> run -> FAIL
#       -> [model: read rc error, write BASH]  (the dense direction)
#       -> D -> rc -> run -> ...
#
# Both model turns are rc->bash.  The model NEVER writes rc; D is the only rc
# author, so every applied command is valid by construction.  The model's
# reading of the error is a HYPOTHESIS (see internal/returnchan); the goal
# oracle is the only verdict.
#
# Measured: turns-to-goal, with the framer, versus the one-shot baseline.
#
#   ./author/returnchan.sh author/goals/count_lines.spec [outdir]
#
# Env: POSIXRC, REV9CTL, SRVROOT, SRVPORT, MODEL, ROUNDS, MAXTURNS, KEEP=1.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
top=$(dirname "$here")
posixrc=${POSIXRC:-$top/posixrc}
[ -x "$posixrc" ] || ( cd "$top" && go build -o "$posixrc" ./cmd/posixrc )
export POSIXRC=$posixrc
frame=${FRAME:-$top/frame}
[ -x "$frame" ] || ( cd "$top" && go build -o "$frame" ./cmd/frame )
ctl=${REV9CTL:-$top/../rev9ctl}
srvroot=${SRVROOT:-/home/george/soper/plan9iso/fonts}
srvport=${SRVPORT:-8099}
rounds=${ROUNDS:-6}
maxturns=${MAXTURNS:-4}
model=${MODEL:-}

spec=${1:?usage: returnchan.sh <goal.spec> [outdir]}
spec=$(cd "$(dirname "$spec")" && pwd)/$(basename "$spec")
out=${2:-$(mktemp -d)}; mkdir -p "$out"
name=$(basename "$spec" .spec)
gdir=/tmp/rc-$name
gwork=/tmp/rcrun-$name

field() { sed -n "s/^$1: *//p" "$spec" | head -1; }
mlfield() { awk -v k="$1:" '
	$0 ~ "^"k { p=1; sub("^"k" *",""); if ($0!="") print; next }
	/^[a-z_]+:/ { p=0 }
	p { sub(/^  /,""); print }
' "$spec"; }
goal=$(mlfield goal_text)
seed_all=$(mlfield seed)
seedfile=$(printf '%s\n' "$seed_all" | head -1 | cut -d: -f1)
seedbody=$(printf '%s\n' "$seed_all" | sed "1s/^[^:]*: *//" )
checkfile=$(field check_file)
checkwant=$(field check_expect)

guest_clock_fix() {
	local pids
	pids=$("$ctl" 'ps -a' 2>/dev/null | awk '/timesync/ {print $2}')
	for p in $pids; do "$ctl" "echo kill > /proc/$p/ctl" >/dev/null 2>&1 || true; done
	"$ctl" 'aux/timesync -r >[2]/dev/null &' >/dev/null 2>&1 || true
	local e; e=$(date -u +%s)
	"$ctl" "echo $e > /dev/rtc; echo $e > /dev/time" >/dev/null 2>&1 || true
}

# one orchat turn: prompt file on stdin, reply to stdout.  $1 = system prompt.
orchat_turn() {
	local sys=$1 f=$2
	cp "$f" "$srvroot/$name.turn.txt"
	"$ctl" "mkdir -p $gdir" >/dev/null 2>&1 || true
	"$ctl" "hget http://10.0.2.2:$srvport/$name.turn.txt > $gdir/turn.txt" >/dev/null 2>&1
	local mflag=""; case "$model" in '') ;; *) mflag="-model $model";; esac
	"$ctl" ". \$home/lib/private/env; cd $gdir; cat turn.txt | /usr/glenda/soper/gofun/orchat -system '$sys' -rounds $rounds -noreasoning -noexec $mflag" 2>&1 || true
}

# seed the goal's input file on the guest.
seed_input() {
	"$ctl" "rm -rf $gwork; mkdir -p $gwork" >/dev/null 2>&1
	[ -n "$seedfile" ] && [ -n "$seedbody" ] || return 0
	local sc="" first=1
	while IFS= read -r ln; do
		[ -n "$ln" ] || continue
		esc=$(printf '%s' "$ln" | sed "s/'/''/g")
		if [ $first = 1 ]; then sc="$sc echo '$esc' > $seedfile;"; first=0
		else sc="$sc echo '$esc' >> $seedfile;"; fi
	done <<EOF2
$seedbody
EOF2
	"$ctl" "cd $gwork; $sc" >/dev/null 2>&1 || true
}

# translate the bash: rc -> $out/turnN.rc, map -> $out/turnN.map.  returns 0 if
# translated, 3 if D refused (nothing runs).
translate() {
	local bash=$1 rc=$2 map=$3
	if "$posixrc" -map < "$bash" > "$rc" 2> "$map"; then return 0; fi
	return 3
}

# run the rc on the guest; rc output -> $1, check file -> $2.
run_guest() {
	local rcf=$1 goutf=$2
	cp "$rcf" "$srvroot/$name.applied.rc"
	"$ctl" "cd $gwork; hget http://10.0.2.2:$srvport/$name.applied.rc > prog.rc; rc prog.rc; echo RC-DONE" > "$goutf" 2>&1 || true
}

verdict() { # $1 = guest rc output file; echoes PASS/FAIL
	local got; got=$("$ctl" "cat $gwork/$checkfile" 2>&1 || echo '<missing>')
	case "$got" in *"$checkwant"*) echo PASS;; *) echo FAIL;; esac
}

echo "==============================================================================="
echo "returnchan: $name   (maxturns=$maxturns rounds=$rounds)"
echo "goal: $(printf '%s' "$goal" | tr '\n' ' ')"
echo "==============================================================================="
guest_clock_fix
seed_input

AUTH_SYS="You are an expert POSIX bash programmer on a Linux host with GNU coreutils. Reply with only the requested script; never ask clarifying questions."
FIX_SYS="You read Plan 9 rc(1) errors and write corrected POSIX bash. You are given bash and the rc error that bash produced after translation to rc. Rewrite the bash so it accomplishes the same goal on a system WITHOUT printf/head/cut/bash. NEVER write rc; the translator owns rc. Output ONLY the corrected script between ===SCRIPT and ===ENDSCRIPT."

# correct SIGNAL -- ask the model to rewrite the bash, in the DENSE direction
# (read rc/refusal, write BASH).  Used for both a goal failure (SIGNAL = the
# guest's rc output) and a D refusal (SIGNAL = D's own reason).  Sets $bash_next;
# returns non-zero if the model produced no script.  The model never writes rc;
# the goal oracle remains the only verdict.
correct() {
	local sig=$1
	fp=$out/turn$turns.fixprompt
	{
		echo "GOAL: $(printf '%s' "$goal" | tr '\n' ' ')"
		echo
		echo "BASH YOU WROTE:"
		cat "$bash_cur"
		echo
		echo "RC ERROR (read it in bash terms; do not write rc):"
		printf '%s\n' "$sig"
		echo
		echo "Rewrite the bash. Output ONLY the script between ===SCRIPT and ===ENDSCRIPT."
	} > "$fp"
	bash_next=$out/turn$((turns+1)).bash
	orchat_turn "$FIX_SYS" "$fp" | awk '/===SCRIPT/{f=1;next} /===ENDSCRIPT/{if(f&&!done){f=0;done=1};next} f&&!done{print}' > "$bash_next"
	[ -s "$bash_next" ]
}

# ---- round 0: author -------------------------------------------------------
p=$out/round0.prompt
{
	echo "You are an expert POSIX bash programmer on a Linux workstation."
	echo "Write a short, correct POSIX bash script (3-20 lines) for this goal:"
	echo
	printf '%s\n' "$goal"
	echo
	echo "Output ONLY the script between a line ===SCRIPT and a line ===ENDSCRIPT."
} > "$p"
bash_cur=$out/round0.bash
orchat_turn "$AUTH_SYS" "$p" | awk '/===SCRIPT/{f=1;next} /===ENDSCRIPT/{if(f&&!done){f=0;done=1};next} f&&!done{print}' > "$bash_cur"

turns=0; final=
while [ "$turns" -lt "$maxturns" ]; do
	turns=$((turns+1))
	rc=$out/turn$turns.rc; map=$out/turn$turns.map; gout=$out/turn$turns.out
	final=   # this turn's outcome; the oracle overwrites it, refusals set it
	echo
	echo "----- turn $turns: authored bash -----"
	cat -n "$bash_cur"
	if ! translate "$bash_cur" "$rc" "$map"; then
		echo "  D REFUSED:"; sed 's/^/    /' "$map" | head -3
		echo "  ----- refusal surfaced (loud, not silent corruption) -----"
		# A refusal is the pivot's loudest signal: D names the construct it
		# will not guess ("`set` is a bash builtin with no rc equivalent").
		# That reason is already in bash terms, so feed it back -- the model
		# drops the bash-only construct, or says REFUSE if it is rc-native.
		# The oracle still decides; the loop no longer dies on first refusal.
		final=REFUSED
		correct "$(cat "$map")" || { echo "  model produced no correction; stopping"; break; }
		bash_cur=$bash_next
		continue
	fi
	echo "  D rc:"; sed 's/^/    /' "$rc"
	run_guest "$rc" "$gout"
	echo "  guest rc output:"; sed 's/^/    /' "$gout" | head -6
	final=$(verdict "$gout")
	echo "  goal oracle: $final"
	[ "$final" = PASS ] && break
	# ---- assemble the frame and ask the model for corrected BASH ----------
	echo "  ----- frame (translation proposes; the oracle decides) -----"
	"$frame" -bash "$bash_cur" -map "$map" -rc "$gout" | sed 's/^/    /'
	correct "$(cat "$gout")" || { echo "  model produced no correction; stopping"; break; }
	bash_cur=$bash_next
done

# An exhausted loop that never reached the oracle is neither a pass nor a
# refusal -- say so, rather than inheriting a stale verdict.
[ -n "$final" ] || final=EXHAUSTED

echo
echo "----- score: returnchan/$name -----"
echo "turns-to-goal : $turns"
echo "goal oracle   : $final"
echo "work dir      : $out"
[ -n "${KEEP:-}" ] || rm -rf "$out"
