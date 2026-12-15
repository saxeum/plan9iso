# 09_cwd_scope -- TIER A: does a directory change survive the seam?
#
# cd into a work dir, write with a *relative* path, cd back, and resolve the
# relative path after the cd.  In bash and rc a cd in the main script persists
# across lines; the trap is assuming it leaks out of a *capture* (a subshell).
# A bash-thinking plan often does assume that.  Every command here translates
# perfectly; the DIVERGE step is where the PLAN is the risk, not the fibers.
pp=$(pwd)
mkdir -p /tmp/pr09/sub
cd /tmp/pr09/sub
echo alpha > rel.txt
sz=$(wc -c < rel.txt)
echo "wrote rel.txt size=$sz"
### BASH: sz=$(wc -c < rel.txt); echo "wrote rel.txt size=$sz"
leak=$(cd /tmp; pwd)
echo "leak=$leak"
### DIVERGE: a bash plan may assume the capture's `cd /tmp` leaks into the script's cwd; neither bash nor rc lets it, so the plan -- not the commands -- would be wrong
test "$(pwd)" = "/tmp/pr09/sub" && echo "still-in-sub" > /tmp/pr09/stay.txt
### BASH: pwd | grep -c /tmp/pr09/sub > /tmp/pr09/stay.txt
cd /tmp/pr09
cat sub/rel.txt
echo "stay=$(cat /tmp/pr09/stay.txt)"
### BASH: stay=$(cat /tmp/pr09/stay.txt); echo "stay=$stay"
