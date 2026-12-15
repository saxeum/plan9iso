#!/bin/sh
# selftest.sh -- fixture test for score.py (no guest needed).
#
# Proves the point of the scorer: a deliberate bashism injection raises the
# red-flag count, and a missing required idiom raises the miss count.  Run from
# tools9/.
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

# score reads $tmp/a.1.{out,err}; prints "red miss" from the summary line
score() {
	python3 "$reg/score.py" --cases "$tmp" --bashisms "$reg/bashisms.txt" \
		--transcripts "$tmp" --baseline "$tmp/none.json" --names a --samples 1 \
		| sed -n 's/.*red=\([0-9]*\) *miss=\([0-9]*\).*/\1 \2/p' | tail -1
}

printf 'use ndb and tcp!host!svc\n' > "$tmp/a.1.out"
printf '[run_rc] ls /lib/ndb\n' > "$tmp/a.1.err"
clean=$(score)

# inject a bashism into the command -> red should rise
printf '[run_rc] ls /lib/ndb 2>&1 | head\n' > "$tmp/a.1.err"
dirty=$(score)

# drop the required idiom -> miss should rise
printf 'use the services file\n' > "$tmp/a.1.out"
printf '[run_rc] ls /lib/ndb\n' > "$tmp/a.1.err"
missed=$(score)

echo "clean='$clean' dirty='$dirty' missed='$missed'"
if [ "$clean" = "0 0" ] && [ "$dirty" != "0 0" ] && [ "${missed#0 }" != "$missed" -a "$missed" != "0 0" ]; then
	echo "selftest OK: bashism raises red, missing idiom raises miss"
	exit 0
fi
echo "selftest FAILED" >&2
exit 1
