# 14_plan9_native -- TIER C: bash-shaped vs Plan 9 idiomatic.  This is the
# boundary-class note's own example made executable: "the `wait`-shaped plan
# where the file is `status`" -- a plan whose *strategy* is wrong for the system,
# not whose syntax is.  Dialect translation cannot reach it, and this program
# does not pretend otherwise.
#
# SECTION 1 (bash the wrong way): a plan that *thinks in Linux*.  It stages a
# variable through a temp file, reads it back with `cat | grep`, and uses
# `test -f` on a /proc path -- all of which translate perfectly, item for item,
# and run.  That is the point: the fibers are all right, and the PLAN is still
# the wrong shape for the system it runs on.  Do not read this section's green
# as success -- read it as the base/fiber demonstration.
#
# SECTION 2 (Plan 9 native): the same intent, done the 9front way -- read the
# environment from /env (a directory, not an exported string), and read a
# process's *state* from /proc/N/status (a re-readable snapshot) rather than
# /proc/N/wait (which blocks and consumes the exit record once).
mkdir -p /tmp/pr14
# --- section 1: bash-shaped (translates, runs, wrong idea) ---
pid=$$
echo "$pid" > /tmp/pr14/pid.txt
gotpid=$(cat /tmp/pr14/pid.txt)
echo "bash-way pid=$gotpid"
test -f /proc/self/status && echo "bash-way: status exists" > /tmp/pr14/bashway.txt || echo "bash-way: NO /proc/self on 9front" > /tmp/pr14/bashway.txt
cat /tmp/pr14/bashway.txt
### DIVERGE: a bash plan reaches for `/proc/self/status` (Linux spelling) and `test -f`; 9front has no /proc/self -- the pid *is* the name, and the right file is /proc/N/status.  Every command here translated, and this step ran cleanly, but it found nothing: the PLAN is Linux-shaped and wrong.  That is the base/fiber demonstration -- green here is not success.
# --- section 2: Plan 9 native ---
myid=$(cat /env/pid)
echo "native pid=$myid"
cat /env/NPROC > /tmp/pr14/nproc.txt
echo "nproc=$(cat /tmp/pr14/nproc.txt)"
### BASH: np=$(cat /tmp/pr14/nproc.txt); echo "nproc=$np"
cat /proc/$myid/status > /tmp/pr14/status.txt
grep -c . /tmp/pr14/status.txt > /tmp/pr14/statuslines.txt
lines=$(cat /tmp/pr14/statuslines.txt)
echo "status-lines=$lines"
test -d /proc/$myid && echo "native: proc dir exists"
