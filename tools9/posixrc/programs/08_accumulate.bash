# 08_accumulate -- TIER A: state carried across the seam.
#
# A counter is accumulated, then read several steps later and used in a status
# check spanning a pipeline.  CEGIS theory says the finite regime ends here: a
# variable set in step 1 may not mean the same thing in step 6.  Every command
# here translates; the risk is the PLAN.
#
# Accumulation the bash way is a loop -- which posixrc *refuses* (single-command
# scope).  The recovery rephrases it into one accumulator step (add 3 at once);
# the value is then carried across the seam in a file and read back later.
mkdir -p /tmp/pr08
echo 0 > /tmp/pr08/n.txt
for i in 1 2 3; do awk '{print $1+1}' /tmp/pr08/n.txt > /tmp/pr08/t; mv /tmp/pr08/t /tmp/pr08/n.txt; done
### BASH: awk '{print $1+3}' /tmp/pr08/n.txt > /tmp/pr08/t; mv /tmp/pr08/t /tmp/pr08/n.txt
n=$(cat /tmp/pr08/n.txt)
echo "acc=$n"
n=$(awk '{print $1+2}' /tmp/pr08/n.txt)
echo "$n" > /tmp/pr08/n.txt
echo "acc2=$n"
sort /tmp/pr08/n.txt | grep -c 5 > /tmp/pr08/seen.txt
seen=$(cat /tmp/pr08/seen.txt)
echo "seen=$seen"
grep -c 5 /tmp/pr08/n.txt | cat > /tmp/pr08/check.txt
echo "acc3=$n"
