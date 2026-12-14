#!/bin/sh
# run-9front.sh -- boot the installed 9front disk with a serial console on a
# unix socket (/tmp/9front.sock) and a QEMU monitor on /tmp/9front.mon,
# alongside the usual GTK display.
#
# Paths default to this repo's layout (../vm/9front.qcow2); override with
# DISK=/path/to/9front.qcow2.  See README.md.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
DISK=${DISK:-$here/../vm/9front.qcow2}
SOCK=${SOCK:-/tmp/9front.sock}
MON=${MON:-/tmp/9front.mon}
NETDEV=${NETDEV:-net0}

# Optional host->guest port forwards (hostfwd=tcp::H-G).  Default: none.
# e.g. HOSTFWD="-netdev user,id=$NETDEV,hostfwd=tcp::5640-:5640"
USERNET=${USERNET:-"-netdev user,id=$NETDEV"}

rm -f "$SOCK" "$MON"

exec qemu-system-x86_64 -name 9front \
  -machine q35,accel=kvm -cpu host -smp 4 -m 4G \
  -drive file="$DISK",if=virtio,format=qcow2,cache=writeback \
  $USERNET -device virtio-net-pci,netdev="$NETDEV" \
  -device virtio-vga -usb -device usb-tablet \
  -rtc base=utc -boot order=c,menu=on \
  -display gtk,gl=off \
  -chardev socket,id=ser0,path="$SOCK",server=on,wait=off \
  -serial chardev:ser0 \
  -monitor unix:"$MON",server=on,wait=off
