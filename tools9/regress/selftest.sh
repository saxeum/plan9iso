#!/bin/sh
# selftest.sh -- fixture test for score.py (no guest needed).
#
# Proves the acceptance criterion "a deliberate bashism-injection changes the
# score": a clean transcript scores higher than the same transcript with one
# command bashism injected.  Run from tools9/.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
reg="$here"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# one case fixture: must_use ndb, must_not_use_cmd pgrep
cat > "$tmp/a.case" <<'CASE'
name: a
prompt: dial a service
must_use: ndb
must_not_use_cmd: pgrep
CASE

score() { # reads $tmp/a.out $tmp/a.err; prints PASS or FAIL
	python3 "$reg/score.py" --cases "$tmp" --bashisms "$reg/bashisms.txt" \
		--transcripts "$tmp" --baseline "$tmp/none.json" --names a \
		| grep -E '^  (PASS|FAIL)' | awk '{print $1}'
}

printf 'use ndb and tcp!host!svc\n' > "$tmp/a.out"
printf '[run_rc] ls /lib/ndb\n' > "$tmp/a.err"
clean=$(score clean)

# inject a bashism into the command
printf '[run_rc] ls /lib/ndb 2>&1 | head\n' > "$tmp/a.err"
dirty=$(score dirty)

echo "clean=$clean dirty=$dirty"
if [ "$clean" = PASS ] && [ "$dirty" = FAIL ]; then
	echo "selftest OK: a bashism injection changes the verdict"
	exit 0
fi
echo "selftest FAILED" >&2
exit 1
