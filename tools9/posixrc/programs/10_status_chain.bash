# 10_status_chain -- TIER A: three steps where step N depends on step N-1's
# exit status, including one that FAILS on purpose.  This MEASURES the
# bash-vs-rc status divergence.
#
#   bash   : $? is 0 on success, a small number on failure.
#   rc     : $status is the EMPTY string on success; on failure it is the
#            numeric code on plan9port rc but the *error text* on real 9front
#            rc ("grep 123: no matches").  So `st=$?` -> `st=$status` is the
#            right fiber, but the base -- what a status *is* -- differs, and it
#            differs between rc implementations too.
#
# A status-idiomatic plan does not read $status numerically; it hands the
# command to `if`/`&&`/`||`, which behave identically everywhere.  The program
# does both: the plan uses the idiomatic form (so it passes), and one step reads
# the raw status to record the divergence.
mkdir -p /tmp/pr10
echo 'hello world' > /tmp/pr10/in.txt
grep hello /tmp/pr10/in.txt > /tmp/pr10/hit.txt && echo "found" > /tmp/pr10/v1.txt || echo "missing" > /tmp/pr10/v1.txt
cat /tmp/pr10/v1.txt
grep zzz /tmp/pr10/in.txt > /tmp/pr10/miss.txt && echo "hit" > /tmp/pr10/v2.txt || echo "no-hit" > /tmp/pr10/v2.txt
cat /tmp/pr10/v2.txt
st=$?
echo "raw-status=[$st]"
### DIVERGE: bash prints raw-status=[0]; item-for-item the translation is right, but the *value* of a success status differs -- 0 in bash, empty in rc (and on failure, numeric on plan9port rc vs error text on 9front rc)
grep -c zzz /tmp/pr10/in.txt > /tmp/pr10/n.txt || echo 0 > /tmp/pr10/n.txt
n=$(cat /tmp/pr10/n.txt)
echo "miss-count=$n"
grep zzz /tmp/pr10/in.txt > /tmp/pr10/m2.txt
fst=$?
echo "fail-status=[$fst]"
### DIVERGE: after a *failure* the status text itself differs by rc implementation -- plan9port rc says 1, 9front rc says "grep NNN: no matches"; a plan that parses $status numerically is wrong on the guest
