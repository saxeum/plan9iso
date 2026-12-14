#!/bin/sh
# enable-serial-console.sh -- add `console=0 b115200` to plan9.ini on the 9fat.
# Run with the 9front VM STOPPED.  Reversible: writes plan9.ini.bak alongside.
set -eu
IMG=${1:-$(cd "$(dirname "$0")/.." && pwd)/vm/9front.qcow2}
MP=/mnt/9fat
NBD=/dev/nbd0

sudo modprobe nbd max_part=16
sudo qemu-nbd -d "$NBD" >/dev/null 2>&1 || true
sudo qemu-nbd -c "$NBD" "$IMG"
sleep 1
sudo mkdir -p "$MP"
sudo mount "$NBD"p1 "$MP"

echo "--- current plan9.ini ---"
cat "$MP/plan9.ini"

if ! sudo test -f "$MP/plan9.ini.bak"; then
	sudo cp "$MP/plan9.ini" "$MP/plan9.ini.bak"
	echo "backed up to plan9.ini.bak"
fi

if grep -q '^console=' "$MP/plan9.ini"; then
	echo "console= already present; leaving as is"
else
	echo 'console=0 b115200' | sudo tee -a "$MP/plan9.ini" >/dev/null
	echo "appended console=0 b115200"
fi

echo "--- new plan9.ini ---"
cat "$MP/plan9.ini"
sync
sudo umount "$MP"
sudo qemu-nbd -d "$NBD"
echo "done; disk detached"
