#!/bin/sh
# regress.sh -- the mode-1 regression suite: unit tests plus both flex corpora.
#
#   ./tests/regress.sh
#
# Exits non-zero if any stage fails.  The mode-2 (live 9term) suite is
# tests/run_sessions.sh.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
top=$(dirname "$here")
cd "$top"
fail=0
echo "== go test =="
go test ./... || fail=1
echo
echo "== flex.sh (translate) =="
./tests/flex.sh | tail -1 || fail=1
echo
echo "== flexdiff.sh (behaviour, main corpus) =="
./tests/flexdiff.sh | tail -1 || fail=1
echo
echo "== flexdiff.sh (behaviour, flex2..5 corpora) =="
for n in 2 3 4 5; do
	./tests/flexdiff.sh "" "tests/flex$n.corpus" | tail -1 || fail=1
done
echo
[ "$fail" = 0 ] && echo "ALL OK" || echo "FAILURES -- see above"
exit "$fail"
