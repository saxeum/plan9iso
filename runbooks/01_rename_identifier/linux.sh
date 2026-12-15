#!/bin/bash
# 01_rename_identifier -- native Linux binding.
# Rename a literal token, all occurrences, in place.
# params: $1=old $2=new $3...=files
set -eu
old=${1:?old}; new=${2:?new}; shift 2
[ "$#" -ge 1 ] || { echo "no files" >&2; exit 2; }
sed -i "s/${old}/${new}/g" "$@"
