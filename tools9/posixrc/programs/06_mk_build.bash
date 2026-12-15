# 06_mk_build -- a small mk-driven build.  Structure: build a mkfile with
# redirection, run mk, then branch on the result with a || fallback (recovered
# from an if/else), and verify the artifacts the build produced.
mkdir -p /tmp/pr06
echo 'all: a.out b.out' > /tmp/pr06/mkfile
echo '	echo built all' >> /tmp/pr06/mkfile
echo 'a.out:' >> /tmp/pr06/mkfile
echo '	echo aaa > a.out' >> /tmp/pr06/mkfile
echo 'b.out:' >> /tmp/pr06/mkfile
echo '	echo bbb > b.out' >> /tmp/pr06/mkfile
cd /tmp/pr06
mk > /tmp/pr06/build.log
if [ -f /tmp/pr06/a.out ]; then echo "build-ok" > /tmp/pr06/status.txt; else echo "build-failed" > /tmp/pr06/status.txt; fi
### BASH: test -f /tmp/pr06/a.out && echo "build-ok" > /tmp/pr06/status.txt || echo "build-failed" > /tmp/pr06/status.txt
cat /tmp/pr06/status.txt
cat /tmp/pr06/a.out /tmp/pr06/b.out
