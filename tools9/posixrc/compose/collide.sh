# level 4b -- a composition failure that ISOLATION CANNOT SEE.
#
# Each unit below is CORRECT ALONE.  Together they are wrong, because they share
# a temp path and a variable name that neither resets.  This is the property no
# per-program test has: two translations can each be right and the *batch* still
# be wrong.  The driver reports it as axis7 FAIL while axis6 (bash vs rc) may
# still PASS -- both shells agree, and both are wrong -- which is exactly the
# point: agreement is not correctness when the units were only ever tested alone.

# @@unit alpha_writes_scratch
mkdir -p /tmp/l4c
echo 'alpha-payload' > /tmp/l4c/scratch.txt
n=$(wc -l < /tmp/l4c/scratch.txt)
echo "alpha read $n line" > /tmp/l4c/assert_alpha.txt

# @@unit beta_clobbers_scratch
# beta uses the SAME path name for its own, different purpose.  Alone, fine.
echo 'beta-payload' > /tmp/l4c/scratch.txt
echo 'beta done' > /tmp/l4c/assert_beta.txt

# @@unit gamma_reads_scratch
# gamma expects alpha's payload.  Alone (after alpha) it is right; after beta it
# is wrong -- and no command of gamma's is mistranslated.
payload=$(cat /tmp/l4c/scratch.txt)
echo "gamma saw $payload" > /tmp/l4c/assert_gamma.txt
cat /tmp/l4c/assert_gamma.txt
