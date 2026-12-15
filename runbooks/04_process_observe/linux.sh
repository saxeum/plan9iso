#!/bin/bash
# 04_process_observe -- native Linux binding.
# params: $1=pid   prints the process state letter (e.g. S, R, Z)
set -eu
pid=${1:?pid}
# /proc/N/stat field 3 is the state.  The comm field can contain spaces/parens,
# so split after the LAST ')': the state is the first field after it.
awk '{ n=0; for(i=1;i<=NF;i++) if($i ~ /\)$/) n=i; print $(n+1) }' /proc/"$pid"/stat
