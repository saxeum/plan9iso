#!/bin/sh
# 9term-demo.sh -- show the translator in action in a live 9term window.
#
# Starts (or reuses) a plan9port 9term running rc, then *types* translated
# commands into it: a bash command goes in on the host, the translator emits
# rc, and the rc is injected into the window where rc runs it.  What you see on
# screen is the bash-thinker's intent running as idiomatic rc.
#
#   ./9term-demo.sh                 # run the built-in showcase
#   ./9term-demo.sh 'ls 2>&1' ...   # inject specific bash commands
#
# Env:
#   POSIXRC    host translator binary (default: ./posixrc, built if missing)
#   FONT       ian 9term font (default /mnt/font/MonofurNFM/20/font)
#   FONTSIZE   override the size in FONT
#   NO_START   set to use an already-running 9term
#
# Needs: plan9port (9term, rc), X11 with xdotool, $DISPLAY.  Linux host only.
set -eu

here=$(cd "$(dirname "$0")" && pwd)
posixrc=${POSIXRC:-$here/posixrc}
font=${FONT:-/mnt/font/MonofurNFM/20/font}

need() { command -v "$1" >/dev/null 2>&1 || { echo "9term-demo: need $1" >&2; exit 1; }; }
need xdotool
[ -n "${DISPLAY:-}" ] || { echo "9term-demo: no \$DISPLAY" >&2; exit 1; }
[ -x "$posixrc" ] || ( cd "$here" && go build -o "$posixrc" ./cmd/posixrc )

find9term() { xdotool search --class 9term 2>/dev/null | head -1; }

if [ -z "${NO_START:-}" ] && [ -z "$(find9term)" ]; then
	echo "9term-demo: starting 9term -f $font rc"
	setsid /usr/lib/plan9/bin/9term -f "$font" rc >/tmp/9term.log 2>&1 </dev/null &
	sleep 2
fi
win=$(find9term)
[ -n "$win" ] || { echo "9term-demo: no 9term window" >&2; exit 1; }

# bring it to the pointer so it is actually in front of the user, sized large
eval "$(xdotool getmouselocation --shell)"   # -> X, Y
xdotool windowactivate --sync "$win" >/dev/null 2>&1 || true
xdotool windowraise "$win" >/dev/null 2>&1 || true
wmctrl -i -r "$win" -e 0,"$((X-1100))","$((Y-650))",2200,1300 >/dev/null 2>&1 || true
sleep 0.5

inject() {
	rc=$("$posixrc" "$1" 2>&1)
	printf 'bash: %s\n' "$1"
	printf '%s\n' "$rc" | sed 's/^/  rc: /'
	# type each rc line separately: a raw newline inside 'xdotool type' is
	# swallowed by 9term, which would join a multi-statement translation.
	printf '%s\n' "$rc" | while IFS= read -r line; do
		xdotool windowactivate --sync "$win" >/dev/null 2>&1 || true
		xdotool type --clearmodifiers --delay 20 -- "$line"
		xdotool key --clearmodifiers Return
		sleep 0.35
	done
	sleep 0.3
}

if [ "$#" -gt 0 ]; then
	for c in "$@"; do inject "$c"; done
else
	inject 'echo "--- a bash-thinking agent, an idiomatic rc body ---"'
	inject 'ls -l 2>&1 | grep 9term'
	inject 'echo "the time is $(date)"'
	inject 'echo $HOME'
	inject 'cat /no/such/file 2>/dev/null; echo still here'
	inject 'echo one > /tmp/9term-out.txt; cat /tmp/9term-out.txt'
fi
echo "9term-demo: done (window $win)"
