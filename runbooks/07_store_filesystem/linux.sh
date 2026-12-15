#!/bin/bash
# 07_store_filesystem -- native Linux binding.  DESTRUCTIVE.
# params: $1=image $2=size $3=mountpoint $4=payload
# Creates a real ext4 filesystem, mounts it, writes and reads a file.
# Human-authored: the oracle needs a loop device / privileges and can destroy
# data, so this is NOT auto-generated (rule 4).
set -eu
img=${1:?image}; size=${2:?size}; mnt=${3:?mount}; payload=${4:?payload}
[ -b "$img" ] || dd if=/dev/zero of="$img" bs=1M count="$size" status=none
mkfs.ext4 -q "$img"
mkdir -p "$mnt"
mount -o loop "$img" "$mnt"
echo hello > "$mnt/hello.txt"
cat "$mnt/hello.txt"
umount "$mnt"
