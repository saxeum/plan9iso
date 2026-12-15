# 11_background -- TIER B: background a long-ish op, run other work, wait, and
# verify completion.  Exercises `&`, `wait`, and the background pid.
#
# bash gives the last background pid in `$!`; rc gives it in `$apid`.  posixrc
# maps `$!` -> `$apid` (right fiber).  The plan-level question: does a plan that
# captures `$!` right after `&` and later `wait`s on it mean the same thing when
# several commands run in between?  A stray non-background command between the
# `&` and the `wait` does not disturb it in either shell -- but a *second* `&`
# overwrites `$!`/`$apid`, so the plan must capture promptly.
mkdir -p /tmp/pr11
sleep 1 & echo "bg started"
work=$(echo "foreground work done")
echo "$work" > /tmp/pr11/work.txt
cat /tmp/pr11/work.txt
sleep 1 &
bpid=$!
echo "bpid-captured"
wait
echo "waited-bpid=$bpid" > /tmp/pr11/done.txt
cat /tmp/pr11/done.txt
if [ -f /tmp/pr11/done.txt ]; then echo "bg-complete" >> /tmp/pr11/done.txt; fi
### BASH: test -f /tmp/pr11/done.txt && echo "bg-complete" >> /tmp/pr11/done.txt
cat /tmp/pr11/done.txt
