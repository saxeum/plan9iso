# 13_group_subshell -- TIER B: bash grouping.  `( )` is a subshell, `{ }` an
# in-shell group; posixrc refuses BOTH (they are not yet in the subset), so the
# point of this program is to MEASURE the refusal and the honest recovery, not
# to pass by luck.
#
# Recovery is native rc grouping: `{ ... }` for a group, `@{ ... }` for a
# subshell.  Native rc braces do not take `;` separators the bash way (an rc
# block is newline- or `;`-terminated commands too, but there is no trailing
# `;` before `}`), and a stream redirect on a group works the same.
mkdir -p /tmp/pr13
( echo one; echo two ) > /tmp/pr13/s1.txt
### RC: { echo one; echo two } > /tmp/pr13/s1.txt
{ echo three; echo four; } > /tmp/pr13/s2.txt
### RC: { echo three; echo four } > /tmp/pr13/s2.txt
cat /tmp/pr13/s1.txt /tmp/pr13/s2.txt
( cd /tmp; pwd ) > /tmp/pr13/sub.txt
### RC: @{ cd /tmp; pwd } > /tmp/pr13/sub.txt
echo "sub=$(cat /tmp/pr13/sub.txt)"
### BASH: sub=$(cat /tmp/pr13/sub.txt); echo "sub=$sub"
echo hi | { cat; } > /tmp/pr13/grp.txt
### RC: echo hi | { cat } > /tmp/pr13/grp.txt
cat /tmp/pr13/grp.txt
