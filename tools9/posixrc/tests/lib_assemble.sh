#!/bin/bash
# lib_assemble.sh -- shared machinery for turning a program (a list of POSIX
# steps) into assembled rc.  Sourced by run_program.sh (one program, with a
# transcript) and compose.sh (many programs, one script).
#
# Contract.  Source this file, then call:
#
#   assemble_program <prog.bash> <out.rc> <out.stats>
#
# It writes the assembled rc to <out.rc> and a stats file (key=value lines) to
# <out.stats> with: nok nref nrecover nbypass ndiverge constructs.  If TRACE=1
# it also prints the human transcript to stdout.  POSIXRC is the translator.

# --- helpers ---------------------------------------------------------------
_a_note() { # append a construct name once (uses caller-local $constructs)
	case " $constructs " in *" $1 "*) ;; *) constructs="$constructs $1";; esac
}
# note_constructs -- axis 3: which POSIX structures the translator carried.
note_constructs() {
	local s=$1
	case "$s" in *"|"*)    _a_note pipeline;; esac
	case "$s" in *"&&"*)   _a_note "&&";; esac
	case "$s" in *"||"*)   _a_note "||";; esac
	case "$s" in *'$('*)   _a_note "cmd-subst";; esac
	case "$s" in *'`'*)    _a_note "backtick";; esac
	case "$s" in *">>"*)   _a_note "redirect-append";; esac
	case "$s" in *"2>&1"*) _a_note "redirect-fd-dup";; esac
	case "$s" in *">"*)    _a_note "redirect-out";; esac
	case "$s" in *"<"*)    _a_note "redirect-in";; esac
	case "$s" in *'*'*|*'?'*|*'['*) _a_note glob;; esac
	case "$s" in *'"'*)    _a_note "double-quote";; esac
	case "$s" in *"'"*)    _a_note "single-quote";; esac
	case "$s" in *'$'*)    _a_note "var-expand";; esac
	case "$s" in [A-Za-z_]*"="*) _a_note "var-assign";; esac
	case "$s" in *"&")     _a_note background;; esac
	case "$s" in while*|until*) _a_note while-loop;; esac
	case "$s" in for*|"do "*) _a_note for-loop;; esac
}

# directives_after -- echo every `### ...` line immediately following line $1
directives_after() { # $1=file $2=lineno
	local f=$1 ln=$2 nxt
	while :; do
		ln=$((ln+1))
		nxt=$(sed -n "${ln}p" "$f")
		case "$nxt" in '###'*) printf '%s\n' "$nxt";; *) break;; esac
	done
}
# pick_dir -- from a block, echo the payload of the first `### PREFIX:` line
pick_dir() { # $1=block $2=prefix
	printf '%s\n' "$1" | sed -n "s|^${2} *||p" | head -1
}

# --- the assembler ---------------------------------------------------------
assemble_program() { # <prog.bash> <out.rc> <out.stats>
	local prog=$1 out=$2 stats=$3
	local posixrc=${POSIXRC:?POSIXRC must point at the translator}
	local trace=${TRACE:-0}

	: > "$out"
	local step=0 lineno=0 nok=0 nref=0 nrecover=0 nbypass=0 ndiverge=0 constructs=""
	local line bashcmd rc st refreason blk rephrase native rrc reason

	while IFS= read -r line; do
		lineno=$((lineno+1))
		case "$line" in ''|'#'*) continue;; '###'*) continue;; esac
		step=$((step+1))
		bashcmd=$line
		blk=""
		[ "$trace" = 1 ] && printf '\n[%02d] BASH: %s\n' "$step" "$bashcmd"

		rc=""; st=0
		rc=$("$posixrc" "$bashcmd" 2>/dev/null) && st=0 || st=$?
		refreason=$( { "$posixrc" "$bashcmd" >/dev/null; } 2>&1 ) || true
		refreason=${refreason#*: }

		if [ "$st" = 0 ]; then
			nok=$((nok+1))
			[ "$trace" = 1 ] && printf '     RC  : %s\n' "$(printf '%s' "$rc" | tr '\n' ';')"
			printf '%s\n' "$rc" >> "$out"
			note_constructs "$bashcmd"
		else
			nref=$((nref+1))
			[ "$trace" = 1 ] && printf '     REFUSED: %s\n' "$(printf '%s' "$refreason" | sed 's/^refused: //')"
			blk=$(directives_after "$prog" "$lineno")
			rephrase=$(pick_dir "$blk" "### BASH:")
			native=$(pick_dir "$blk" "### RC:")
			case "$blk" in
			*"### BASH:"*)
				[ "$trace" = 1 ] && printf '     RECOVER (rephrase): %s\n' "$rephrase"
				note_constructs "$rephrase"; _a_note "if-recovered"
				if ! rrc=$("$posixrc" "$rephrase" 2>&1); then
					[ "$trace" = 1 ] && printf '       rephrase also refused: %s\n' "$rrc"
				fi
				[ "$trace" = 1 ] && printf '       RC: %s\n' "$(printf '%s' "$rrc" | tr '\n' ';')"
				printf '%s\n' "$rrc" >> "$out"
				nrecover=$((nrecover+1))
				;;
			*"### RC:"*)
				[ "$trace" = 1 ] && printf '     RECOVER (native rc, BYPASS): %s\n' "$native"
				_a_note "control-flow-native-rc"
				printf '%s\n' "$native" >> "$out"
				nrecover=$((nrecover+1)); nbypass=$((nbypass+1))
				;;
			*)
				[ "$trace" = 1 ] && printf '     *** NO RECOVERY -- step dropped\n'
				;;
			esac
		fi

		[ -n "$blk" ] || blk=$(directives_after "$prog" "$lineno")
		reason=$(pick_dir "$blk" "### DIVERGE:")
		if [ -n "$reason" ]; then
			[ "$trace" = 1 ] && printf '     DIVERGE (right fiber, wrong base): %s\n' "$reason"
			ndiverge=$((ndiverge+1))
		fi
	done < "$prog"

	{
		echo "nok=$nok"
		echo "nref=$nref"
		echo "nrecover=$nrecover"
		echo "nbypass=$nbypass"
		echo "ndiverge=$ndiverge"
		printf 'constructs=%s\n' "$constructs"
	} > "$stats"
}
