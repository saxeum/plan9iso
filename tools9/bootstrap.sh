#!/bin/sh
# bootstrap.sh -- bring up the host<->guest channel from a booted 9front.
#
# Assumes the VM is running and the guest is at an rc shell prompt (serial
# console).  It:
#   1. starts rev9host  (host side of the reverse channel)
#   2. starts serial9d  (serial console bridge, for the initial fetch)
#   3. fetches the guest-side rev9 binary over HTTP and runs it
#   4. verifies the channel with rev9ctl
#
#	  ./bootstrap.sh
#
# Env: SRVROOT (host HTTP dir served on :8099, default ../fonts),
#      SRVPORT (default 8099), GUESTDIR (default $home/soper/gofun).
set -eu
here=$(cd "$(dirname "$0")" && pwd)

SRVROOT=${SRVROOT:-$here/../fonts}
SRVPORT=${SRVPORT:-8099}
GUESTDIR=${GUESTDIR:-'$home/soper/gofun'}

echo "== 1/4 rev9host =="
if pgrep -f rev9host >/dev/null 2>&1; then
	echo "rev9host already running"
else
	setsid "$here/rev9host" -tcp 0.0.0.0:27182 -sock /tmp/rev9.sock \
		</dev/null >/tmp/rev9host.log 2>&1 &
	sleep 1
	echo "started rev9host (log /tmp/rev9host.log)"
fi

echo "== 2/4 HTTP server for guest fetches (:8099, root $SRVROOT) =="
if ! ss -tlnp 2>/dev/null | grep -q ":$SRVPORT "; then
	( cd "$SRVROOT" && setsid python3 -m http.server "$SRVPORT" --bind 0.0.0.0 \
		</dev/null >/tmp/http9.log 2>&1 & )
	sleep 1
	echo "started http.server on :$SRVPORT"
else
	echo "port $SRVPORT already served"
fi

echo "== 3/4 serial bridge =="
[ -p /tmp/serin ] || mkfifo /tmp/serin
if pgrep -f serial9d >/dev/null 2>&1; then
	echo "serial9d already running"
else
	setsid "$here/serial9d" -sock /tmp/9front.sock -in /tmp/serin -out /tmp/serial.log \
		</dev/null >/tmp/serial9d.err 2>&1 &
	sleep 1
	echo "started serial9d (console log /tmp/serial.log)"
fi

echo "== 4/4 fetch + start rev9 in the guest =="
"$here/send9" "hget http://10.0.2.2:$SRVPORT/rev9 > /tmp/rev9.new; chmod +x /tmp/rev9.new; \
	mv /tmp/rev9.new $GUESTDIR/rev9"
sleep 2
"$here/send9" "cd $GUESTDIR; rev9 >>[2] /tmp/rev9.err &"
sleep 3

if "$here/rev9ctl" 'echo CHANNEL-OK' 2>/dev/null | grep -q CHANNEL-OK; then
	echo "channel up: use ./rev9ctl 'cmd'"
else
	echo "channel NOT up -- check /tmp/serial.log and /tmp/rev9host.log" >&2
	exit 1
fi
