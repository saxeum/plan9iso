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
#
# and the recovery rc is appended instead.  The assembled rc then runs under a
# real rc (the guest via rev9ctl, or host plan9port with RC=host), and the
# program's own output proves it worked.
#
# Scores five axes per program:
#   (1) ran correctly?   (2) refusals & recovery success
#   (3) distinct constructs crossed   (4) translator bypasses (native rc)
#   (5) right-fibers-wrong-base: steps that translated *perfectly* (the fiber is
#       right) yet whose PLAN meaning differs between bash and rc (the base is
#       wrong) -- state across a loop seam, $status empty-on-success, cwd scope.
#       A step declares this with a following `### DIVERGE: <reason>` line; a
#       program that translates every step yet fails its own .expect is also
#       counted (auto), because the commands were right and the plan was wrong.
#
# Env: POSIXRC, RC=host (run on plan9port rc), REV9CTL, BOTH=1 (also run on the
#      other target and report host-vs-guest divergence).
set -eu
here=$(cd "$(dirname "$0")" && pwd)
top=$(dirname "$here")
posixrc=${POSIXRC:-$top/posixrc}
[ -x "$posixrc" ] || ( cd "$top" && go build -o "$posixrc" ./cmd/posixrc )
prog=${1:?usage: run_program.sh <program.bash>}
prog=$(cd "$(dirname "$prog")" && pwd)/$(basename "$prog")
name=$(basename "$prog" .bash)

work=$(mktemp -d); trap 'rm -rf "$work"' EXIT
gwork=/tmp/prog_$name
assembled=$work/prog.rc
: > "$assembled"
ctl=${REV9CTL:-$top/../rev9ctl}
srvroot=${SRVROOT:-/home/george/soper/plan9iso/fonts}
srvport=${SRVPORT:-8099}
hostrc=${PLAN9:-/usr/lib/plan9}/bin/rc

# ---- the two targets ------------------------------------------------------
run_host()   { ( cd "$work" && "$hostrc" < "$1" ) 2>&1; }
run_guest()  {
	local f=$1
	"$ctl" "mkdir -p $gwork" >/dev/null 2>&1 || true
	cp "$f" "$srvroot/$name.rc" 2>/dev/null || { echo "run_program: cannot stage $f" >&2; return 1; }
	"$ctl" "hget http://10.0.2.2:$srvport/$name.rc > $gwork/prog.rc; rc $gwork/prog.rc" 2>&1
}
mode=${RC:-guest}
if [ "$mode" = host ]; then rcrun=run_host; else rcrun=run_guest; fi

# ---- transcript header ----------------------------------------------------
echo "==============================================================================="
echo "program: $name   (mode: $mode)"
echo "source : $prog"
echo "==============================================================================="

step=0; lineno=0; nok=0; nref=0; nrecover=0; nbypass=0; ndiverge=0; constructs=""
note() { case " $constructs " in *" $1 "*) ;; *) constructs="$constructs $1";; esac; }
# note_constructs -- axis 3: which POSIX structures the translator carried.
note_constructs() {
	local s=$1
	case "$s" in *"|"*)    note pipeline;; esac
	case "$s" in *"&&"*)   note "&&";; esac
	case "$s" in *"||"*)   note "||";; esac
	case "$s" in *'$('*)   note "cmd-subst";; esac
	case "$s" in *'`'*)    note "backtick";; esac
	case "$s" in *">>"*)   note "redirect-append";; esac
	case "$s" in *"2>&1"*) note "redirect-fd-dup";; esac
	case "$s" in *">"*)    note "redirect-out";; esac
	case "$s" in *"<"*)    note "redirect-in";; esac
	case "$s" in *'*'*|*'?'*|*'['*) note glob;; esac
	case "$s" in *'"'*)    note "double-quote";; esac
	case "$s" in *"'"*)    note "single-quote";; esac
	case "$s" in *'$'*)    note "var-expand";; esac
	case "$s" in [A-Za-z_]*"="*) note "var-assign";; esac
	case "$s" in *"&")     note background;; esac
	case "$s" in while*|until*) note while-loop;; esac
	case "$s" in for*|"do "*) note for-loop;; esac
}

# directives_after -- echo every `### ...` line immediately following line $1
directives_after() {
	local ln=$1 nxt
	while :; do
		ln=$((ln+1))
		nxt=$(sed -n "${ln}p" "$prog")
		case "$nxt" in '###'*) printf '%s\n' "$nxt";; *) break;; esac
	done
}
# pick_dir -- from a block, echo the payload of the first `### PREFIX:` line
pick_dir() { # $1 = block, $2 = prefix (e.g. "### BASH:")
	printf '%s\n' "$1" | sed -n "s|^${2} *||p" | head -1
}

# ---- walk the program -----------------------------------------------------
while IFS= read -r line; do
	lineno=$((lineno+1))
	case "$line" in ''|'#'*) continue;; '###'*) continue;; esac
	step=$((step+1))
	bashcmd=$line
	blk=""   # per-step: reset the directive block
	printf '\n[%02d] BASH: %s\n' "$step" "$bashcmd"

	rc=""; st=0
	rc=$("$posixrc" "$bashcmd" 2>/dev/null) && st=0 || st=$?
	refreason=$( { "$posixrc" "$bashcmd" >/dev/null; } 2>&1 ) || true
	refreason=${refreason#*: }

	if [ "$st" = 0 ]; then
		nok=$((nok+1))
		printf '     RC  : %s\n' "$(printf '%s' "$rc" | tr '\n' ';')"
		printf '%s\n' "$rc" >> "$assembled"
		note_constructs "$bashcmd"
	else
		nref=$((nref+1))
		printf '     REFUSED: %s\n' "$(printf '%s' "$refreason" | sed 's/^refused: //')"
		blk=$(directives_after "$lineno")
		rephrase=$(pick_dir "$blk" "### BASH:")
		native=$(pick_dir "$blk" "### RC:")
		case "$blk" in
		*"### BASH:"*)
			printf '     RECOVER (rephrase): %s\n' "$rephrase"
			note_constructs "$rephrase"; note "if-recovered"
			rrc=$("$posixrc" "$rephrase" 2>&1) || printf '       rephrase also refused: %s\n' "$rrc"
			printf '       RC: %s\n' "$(printf '%s' "$rrc" | tr '\n' ';')"
			printf '%s\n' "$rrc" >> "$assembled"
			nrecover=$((nrecover+1))
			;;
		*"### RC:"*)
			printf '     RECOVER (native rc, BYPASS): %s\n' "$native"
			note "control-flow-native-rc"
			printf '%s\n' "$native" >> "$assembled"
			nrecover=$((nrecover+1)); nbypass=$((nbypass+1))
			;;
		*)
			printf '     *** NO RECOVERY -- step dropped\n'
			;;
		esac
	fi

	# axis 5: does this *translated* step carry a plan-level divergence?
	[ -n "$blk" ] || blk=$(directives_after "$lineno")
	reason=$(pick_dir "$blk" "### DIVERGE:")
	if [ -n "$reason" ]; then
		printf '     DIVERGE (right fiber, wrong base): %s\n' "$reason"
		ndiverge=$((ndiverge+1))
	fi
done < "$prog"

# ---- run the assembled rc -------------------------------------------------
echo
echo "----- assembled rc ($(grep -c . "$assembled" 2>/dev/null || echo 0) lines) -----"
cat -n "$assembled"
echo "----- run -----"
out=$("$rcrun" "$assembled" || true)
printf '%s\n' "$out"

# ---- verify against the program's own expectations ------------------------
expfile="${prog%.bash}.expect"
ok=PASS
if [ -f "$expfile" ]; then
	while IFS= read -r want; do
		[ -n "$want" ] || continue
		case "$out" in *"$want"*) ;; *) ok=FAIL; echo "MISSING expected: $want";; esac
	done < "$expfile"
fi

# ---- host-vs-guest divergence (axis note) ---------------------------------
hv=""
if [ -n "${BOTH:-}" ]; then
	other=""
	if [ "$mode" = host ]; then other=$(run_guest "$assembled" || true); else other=$(run_host "$assembled" || true); fi
	# normalise pid-like digit runs (>=4 digits): they churn per run/target and
	# are not a divergence of meaning.
	norm() { printf '%s' "$1" | sed -E 's/[0-9]{4,}/PID/g'; }
	if [ "$(norm "$other")" = "$(norm "$out")" ]; then hv="same"; else hv="DIFFER"; fi
	echo
	echo "----- host-vs-guest: $hv -----"
	[ "$hv" = DIFFER ] && { echo "  (the other target said:)"; printf '%s\n' "$other" | sed 's/^/    /'; }
fi

# ---- axis 5, second half: all fibers translated yet the plan still failed --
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
