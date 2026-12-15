#!/bin/rc
# 04_process_observe -- native Plan 9 binding.
# CORRECTED after a guest run: /proc/N/status is a SINGLE line whose FIRST
# field is the process name, not the state.  Raw (pid of `sleep 100 &`):
#
#   sleep          glenda     Sleep     0 0 0 0 0 0 12 10 10
#
# So the state is FIELD 3 (`Sleep`, not `Sleeping`), and `sed 1q` printed the
# wrong thing.  This is base divergence: Linux reads /proc/N/stat field 3 too,
# but the file LAYOUT differs, and there is no /proc/self on 9front at all.
# params: $1=pid
pid=$1
awk '{print $3; exit}' /proc/^$pid^/status
