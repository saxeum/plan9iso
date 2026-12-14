#!/bin/sh
# 9mount.sh -- mount the 9front guest's filesystem on the host via 9P.
#
# QEMU user networking (slirp) lets the guest dial out but not the host in, so
# we add a hostfwd with the QEMU monitor, start exportfs(4) in the guest on a
# matching port, and mount it with plan9port's 9pfuse.
#
#	./9mount.sh [-d DIR] [-p PORT] [-m MOUNTPOINT] [-u USER]
#
#	-d DIR    guest directory to export (default: /)
#	-p PORT   hostfwd port on both host and guest (default: 5640)
#	-m DIR    mount point on the host (default: /home/$USER/9front-mnt)
#	-u USER   exportfs user to attach as (default: none, i.e. read-only-ish)
#
# Requires plan9port (9pfuse) and the QEMU monitor socket /tmp/9front.mon.
# Send commands with rev9ctl; see README.md for the whole picture.
set -eu

DIR=${DIR:-/}
PORT=${PORT:-5640}
MNT=${MNT:-$HOME/9front-mnt}
USER9=${USER9:-none}
NETDEV=${NETDEV:-net0}
MON=${MON:-/tmp/9front.mon}

while getopts d:p:m:u: opt; do
	case $opt in
	d) DIR=$OPTARG ;;
	p) PORT=$OPTARG ;;
	m) MNT=$OPTARG ;;
	u) USER9=$OPTARG ;;
	*) echo "usage: $0 [-d guestdir] [-p port] [-m mountpoint] [-u user]" >&2; exit 2 ;;
	esac
done

here=$(cd "$(dirname "$0")" && pwd)

# 1. host->guest port forward (runtime; not persistent unless added to run script)
python3 "$here/mon.py" "hostfwd_add $NETDEV tcp::$PORT-:$PORT" >/dev/null 2>&1 || true

# 2. start exportfs in the guest (idempotent-ish: ignores an existing listener)
"$here/rev9ctl" "aux/listen1 tcp!*!$PORT /bin/exportfs -r $DIR &" >/dev/null 2>&1 || true

# 3. mount it
mkdir -p "$MNT"
if mount | grep -q " $MNT "; then
	echo "already mounted at $MNT"
	exit 0
fi
PLAN9=${PLAN9:-/usr/lib/plan9}
if [ -x "$PLAN9/bin/9pfuse" ]; then
	# 9pfuse forks into the background; if it inherits our stdout/stderr it
	# keeps the caller's pipe open forever, so a wrapper doing
	#   make 9p-up | tail
	# hangs even though we return.  Detach its stdio from ours.
	"$PLAN9/bin/9pfuse" "tcp!127.0.0.1!$PORT" "$MNT" </dev/null >/dev/null 2>&1
else
	echo "9pfuse not found under \$PLAN9=$PLAN9; install plan9port" >&2
	exit 1
fi
sleep 1
echo "mounted $DIR from guest at $MNT (port $PORT)"
ls "$MNT" | head
