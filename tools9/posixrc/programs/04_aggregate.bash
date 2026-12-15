# 04_aggregate -- aggregate per-file counts across a set of data files.
#
# bash reaches for a loop here.  The interesting recovery is the *rephrase*
# that stays inside the translator's subset: instead of a for-loop, cat the
# whole set into one stream and let awk hold the running total (a pipeline).
# A second recovery shows the capture-first idiom for a quoted substitution.
mkdir -p /tmp/pr04
echo '3 alpha' > /tmp/pr04/one.dat
echo '5 beta' > /tmp/pr04/two.dat
echo '7 gamma' > /tmp/pr04/three.dat
for f in /tmp/pr04/one.dat /tmp/pr04/two.dat /tmp/pr04/three.dat; do awk '{n += $1} END {print n}' $f; done > /tmp/pr04/per.txt
### BASH: cat /tmp/pr04/*.dat | awk '{n += $1} END {print n}' > /tmp/pr04/total.txt
cat /tmp/pr04/total.txt
echo "total=$(cat /tmp/pr04/total.txt)" > /tmp/pr04/summary.txt
### BASH: total=$(cat /tmp/pr04/total.txt); echo "total=$total" > /tmp/pr04/summary.txt
cat /tmp/pr04/summary.txt
sort -rn /tmp/pr04/*.dat | awk '{print NR, $0}' > /tmp/pr04/ranked.txt
cat /tmp/pr04/ranked.txt
