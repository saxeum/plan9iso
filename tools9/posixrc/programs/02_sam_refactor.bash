# 02_sam_refactor -- rename an identifier across several files with sam, then
# verify each result against a golden built by sed.  Structure: multi-file
# setup by redirection, an X (global) sam edit driven from a script we build,
# grep to look for leftovers, and cmp-based verdicts joined with &&.
mkdir -p /tmp/pr02
echo 'func oldname(x int) int { return x }' > /tmp/pr02/a.go
echo 'func call() int { return oldname(1) }' > /tmp/pr02/b.go
echo 'var f = oldname' > /tmp/pr02/c.go
echo 'X ,s/oldname/newname/g' > /tmp/pr02/edit.sam
echo 'X w' >> /tmp/pr02/edit.sam
echo 'q' >> /tmp/pr02/edit.sam
sed 's/oldname/newname/g' /tmp/pr02/a.go > /tmp/pr02/a.want
sed 's/oldname/newname/g' /tmp/pr02/b.go > /tmp/pr02/b.want
sed 's/oldname/newname/g' /tmp/pr02/c.go > /tmp/pr02/c.want
sam -d /tmp/pr02/a.go /tmp/pr02/b.go /tmp/pr02/c.go < /tmp/pr02/edit.sam
grep -l oldname /tmp/pr02/a.go /tmp/pr02/b.go /tmp/pr02/c.go > /tmp/pr02/stale.txt
cmp -s /tmp/pr02/a.go /tmp/pr02/a.want && echo "a-ok" > /tmp/pr02/verdict.txt
cmp -s /tmp/pr02/b.go /tmp/pr02/b.want && echo "b-ok" >> /tmp/pr02/verdict.txt
cmp -s /tmp/pr02/c.go /tmp/pr02/c.want && echo "c-ok" >> /tmp/pr02/verdict.txt
cat /tmp/pr02/verdict.txt
