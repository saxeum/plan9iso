# 05_perfile -- a per-file loop with a distinct side effect per file.  The body
# writes one output file named after its input, so it cannot be rephrased into a
# single pipeline: each iteration has its *own* redirect target.  This is the
# honest bypass case -- the recovery is native rc `for`, not a rephrase, and
# that is what axis 4 measures.
mkdir -p /tmp/pr05
echo 'a1' > /tmp/pr05/x.dat
echo 'b1' > /tmp/pr05/y.dat
echo 'c1' > /tmp/pr05/z.dat
for f in /tmp/pr05/x.dat /tmp/pr05/y.dat /tmp/pr05/z.dat; do wc -l $f > $f.count; done
### RC: for(f in /tmp/pr05/x.dat /tmp/pr05/y.dat /tmp/pr05/z.dat) wc -l $f > $f.count
cat /tmp/pr05/x.dat.count
cat /tmp/pr05/y.dat.count
cat /tmp/pr05/z.dat.count
wc -l /tmp/pr05/x.dat /tmp/pr05/y.dat /tmp/pr05/z.dat
