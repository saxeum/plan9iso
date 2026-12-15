#!/bin/bash
# run_program.sh -- drive a COMPLEX bash program *through* posixrc and run the
# assembled rc for real, logging the full transcript per step.
#
#   ./tests/run_program.sh programs/01_log_report.bash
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
# Scores four axes per program:
#   (1) ran correctly?   (2) refusals & recovery success
#   (3) distinct constructs crossed   (4) translator bypasses (native rc)
#
# Env: POSIXRC (translator), RC=host (run on host plan9port, not the guest),
#      REV9CTL (guest channel).
set -eu
here=$(cd "$(dirname "$0")" && pwd)
top=$(dirname "$here")
posixrc=${POSIXRC:-$top/posixrc}
[ -x "$posixrc" ] || ( cd "$top" && go build -o "$posixrc" ./cmd/posixrc )
prog=${1:?usage: run_program.sh <program.bash>}
prog=$(cd "$(dirname "$prog")" && pwd)/$(basename "$prog")
name=$(basename "$prog" .bash)

# ---- where will the assembled rc run? -------------------------------------
mode=${RC:-guest}
if [ "$mode" = host ]; then
	rcbin=${PLAN9:-/usr/lib/plan9}/bin/rc
	if [ ! -x "$rcbin" ]; then echo "run_program: no plan9port rc at $rcbin" >&2; exit 1; fi
	rcrun() { ( cd "$work" && "$rcbin" < "$1" ) 2>&1; }
else
	ctl=${REV9CTL:-$top/../rev9ctl}
	srvroot=${SRVROOT:-/home/george/soper/plan9iso/fonts}
	srvport=${SRVPORT:-8099}
	rcrun() {
		# ship the assembled rc to the guest via :8099 and run it there
		local f=$1
		"$ctl" "mkdir -p $gwork" >/dev/null 2>&1 || true
		cp "$f" "$srvroot/$name.rc" 2>/dev/null || { echo "run_program: cannot stage $f" >&2; return 1; }
		"$ctl" "hget http://10.0.2.2:$srvport/$name.rc > $gwork/prog.rc; rc $gwork/prog.rc" 2>&1
	}
fi

work=$(mktemp -d); trap 'rm -rf "$work"' EXIT
gwork=/tmp/prog_$name
assembled=$work/prog.rc
: > "$assembled"

# ---- transcript header ----------------------------------------------------
echo "==============================================================================="
echo "program: $name   (mode: $mode)"
echo "source : $prog"
echo "==============================================================================="

step=0; lineno=0; nok=0; nref=0; nrecover=0; nbypass=0; constructs=""
declare -A seen
note() { # record a construct name once
	case " $constructs " in *" $1 "*) ;; *) constructs="$constructs $1";; esac
}
# note_constructs -- scan a bash step for the syntactic constructs it crosses.
# This is axis 3: not *what* runs, but *which* POSIX structures the translator
# had to carry across the boundary.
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

# ---- walk the program -----------------------------------------------------
next_recovery() { # $1 = line number just read; echoes "BASH\t..." or "RC\t..."
	local ln=$1
	# the recovery directive (if any) is the *next* non-empty line and starts ###
	local nxt
	nxt=$(sed -n "$((ln+1))p" "$prog")
	case "$nxt" in
		"### BASH:"*) echo "BASH${nxt#\#\#\# BASH:}";;
		"### RC:"*)   echo "RC${nxt#\#\#\# RC:}";;
		*) echo "";;
	esac
}

declare -A consumed   # line numbers that are recovery directives (skip them)
while IFS= read -r line; do
	lineno=$((lineno+1))
	case "$line" in ''|'#'*) continue;; '###'*) continue;; esac
	step=$((step+1))
	bashcmd=$line
	printf '\n[%02d] BASH: %s\n' "$step" "$bashcmd"

	rc=""; st=0
	rc=$("$posixrc" "$bashcmd" 2>/dev/null) && st=0 || st=$?
	refreason=$( { "$posixrc" "$bashcmd" >/dev/null; } 2>&1 ) || true
	refreason=${refreason#*: }   # drop the leading "refused"/parse prefix

	if [ "$st" = 0 ]; then
		nok=$((nok+1))
		printf '     RC  : %s\n' "$(printf '%s' "$rc" | tr '\n' ';')"
		printf '%s\n' "$rc" >> "$assembled"
		note_constructs "$bashcmd"
	else
		nref=$((nref+1))
		printf '     REFUSED: %s\n' "$(printf '%s' "$refreason" | sed 's/^refused: //')"
		rec=$(next_recovery "$lineno")
		case "$rec" in
		BASH*)
			rephrase=${rec#BASH}
			rephrase=${rephrase# }
			printf '     RECOVER (rephrase): %s\n' "$rephrase"
			note_constructs "$rephrase"
			note "if-recovered"
			rrc=$("$posixrc" "$rephrase" 2>&1) || { printf '       rephrase also refused: %s\n' "$rrc"; }
			printf '       RC: %s\n' "$(printf '%s' "$rrc" | tr '\n' ';')"
			printf '%s\n' "$rrc" >> "$assembled"
			nrecover=$((nrecover+1))
			printf '%s\n' "$step" >> "$work/.skip"
			;;
		RC*)
			native=${rec#RC}
			native=${native# }
			printf '     RECOVER (native rc, BYPASS): %s\n' "$native"
			note "control-flow-native-rc"
			printf '%s\n' "$native" >> "$assembled"
			nrecover=$((nrecover+1)); nbypass=$((nbypass+1))
			printf '%s\n' "$step" >> "$work/.skip"
			;;
		*)
			printf '     *** NO RECOVERY -- step dropped\n'
			;;
		esac
	fi
done < "$prog"

# ---- run the assembled rc -------------------------------------------------
echo
echo "----- assembled rc ($(grep -c . "$assembled" 2>/dev/null || echo 0) lines) -----"
cat -n "$assembled"
echo "----- run -----"
out=$(rcrun "$assembled" || true)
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

echo
echo "----- score: $name -----"
echo "axis1 ran-correctly : $ok"
echo "axis2 refusals      : $nref (recovered $nrecover)"
echo "axis3 constructs    : $(echo $constructs | wc -w) distinct:$constructs"
echo "axis4 translator bypasses (native rc): $nbypass"
