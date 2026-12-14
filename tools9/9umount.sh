#!/bin/sh
# 9umount.sh -- unmount a 9P mount made by 9mount.sh.
#	./9umount.sh [-m MOUNTPOINT]
set -eu
MNT=${MNT:-$HOME/9front-mnt}
while getopts m: opt; do
	case $opt in
	m) MNT=$OPTARG ;;
	*) echo "usage: $0 [-m mountpoint]" >&2; exit 2 ;;
	esac
done
if mount | grep -q " $MNT "; then
	fusermount -u "$MNT" && echo "unmounted $MNT"
else
	echo "$MNT is not mounted"
fi
