#!/bin/sh
# 9term_vnc.sh -- run a 9term on a *private* Xvnc display, so its pointer
# grabs cannot reach the real mouse.  plan9port devdraw grabs the X pointer to
# implement the Plan 9 3-button mouse (snarf on button 2, menu on button 3); on
# the desktop display a stuck grab hijacks the mouse and blocks window resize.
# On a nested display the grab is confined to that display.
#
#   tests/9term_vnc.sh start     # start Xvnc :$DISP + a 9term inside it
#   tests/9term_vnc.sh stop      # kill both (by pidfile, not pkill -f)
#   tests/9term_vnc.sh display   # print the display (e.g. :5)
#
# Env: DISP (display number, default 5), FONT, PLAN9.
set -eu
DISP=${DISP:-5}
PLAN9=${PLAN9:-/usr/lib/plan9}
FONT=${FONT:-/mnt/font/MonofurNFM/40/font}
run=/tmp/9term_vnc
mkdir -p "$run"
xvnc_pid=$run/xvnc$DISP.pid
term_pid=$run/term$DISP.pid

alive() { # $1 = pidfile
	[ -f "$1" ] && kill -0 "$(cat "$1")" 2>/dev/null
}

case "${1:-start}" in
start)
	if ! alive "$xvnc_pid"; then
		setsid Xvnc ":$DISP" -geometry 1600x1000 -depth 24 \
			-rfbport "59$DISP" -SecurityTypes None -AlwaysShared \
			>/tmp/xvnc$DISP.log 2>&1 </dev/null &
		echo $! > "$xvnc_pid"
		sleep 2
	fi
	if ! alive "$term_pid"; then
		DISPLAY=":$DISP" setsid "$PLAN9/bin/9term" -f "$FONT" rc \
			>/tmp/9term$DISP.log 2>&1 </dev/null &
		echo $! > "$term_pid"
		sleep 2
	fi
	echo ":$DISP"
	;;
stop)
	alive "$term_pid" && kill "$(cat "$term_pid")" 2>/dev/null || true
	alive "$xvnc_pid" && kill "$(cat "$xvnc_pid")" 2>/dev/null || true
	rm -f "$term_pid" "$xvnc_pid"
	;;
display) echo ":$DISP" ;;
*) echo "usage: $0 {start|stop|display}" >&2; exit 2 ;;
esac
