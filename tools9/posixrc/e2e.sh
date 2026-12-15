#!/bin/sh
# e2e.sh -- end-to-end test of the *deployed* posixrc on the 9front guest.
#
# Closes the loop the unit tests can't: cross-build the real plan9/amd64
# binary, ship it to the guest through the same :8099 path the guest uses for
# orchat, run it there, and confirm the guest binary produces exactly the same
# translations as the host binary.
#
#   ./e2e.sh
#
# Env:
#   SRVROOT   dir served on :8099 (default: ../../fonts, the shared checkout's)
#   SRVPORT   port (default 8099)
#   REV9CTL   path to rev9ctl (default: ../rev9ctl)
#
# Skips (exit 0) with a message if the guest channel or the HTTP server is
# unavailable, so it is safe to run anywhere.  Requires a *built* host CLI for
# the host side (make build), and a served SRVROOT that :8099 is serving.
set -eu

here=$(cd "$(dirname "$0")" && pwd)
# :8099 is served by the plan9iso checkout running 'make bootstrap', which in
# a worktree setup is the *shared* checkout, not this worktree.  Default to the
# shared checkout's fonts/ and let the fetch check below confirm it.
srvroot=${SRVROOT:-/home/george/soper/plan9iso/fonts}
srvport=${SRVPORT:-8099}
ctl=${REV9CTL:-$here/../rev9ctl}
guestbin=/tmp/posixrc.e2e

rcq() { printf "'%s'" "$(printf '%s' "$1" | sed "s/'/''/g")"; }

say()  { printf '%s\n' "$*"; }
skip() { say "e2e: SKIP: $*"; exit 0; }
fail() { say "e2e: FAIL: $*"; exit 1; }

[ -x "$ctl" ] || skip "no rev9ctl at $ctl (run 'make tools' in tools9)"
[ -d "$srvroot" ] || skip "no SRVROOT dir $srvroot (set SRVROOT)"
"$ctl" 'echo alive' >/dev/null 2>&1 || skip "guest channel not answering"

# 1. build the host CLI (for host-side translation) and the guest artifact
say "== e2e: building host CLI and plan9/amd64 artifact =="
( cd "$here" && go build -o hostposixrc ./cmd/posixrc )
( cd "$here" && GOOS=plan9 GOARCH=amd64 go build -o "$here/posixrc.plan9" ./cmd/posixrc )
cp "$here/posixrc.plan9" "$srvroot/posixrc.e2e"
say "   staged $srvroot/posixrc.e2e ($(wc -c < "$srvroot/posixrc.e2e") bytes)"

# 2. fetch and run it on the guest
say "== e2e: fetching on the guest via 10.0.2.2:$srvport =="
want_size=$(wc -c < "$here/posixrc.plan9")
if ! "$ctl" "hget http://10.0.2.2:$srvport/posixrc.e2e > $guestbin; chmod +x $guestbin; echo fetched" 2>&1 | grep -q fetched; then
	fail "guest could not fetch from 10.0.2.2:$srvport (is :8099 serving $srvroot?)"
fi
got_size=$("$ctl" "ls -l $guestbin" 2>&1 | sed -n 's/.*M [0-9]* [a-z]* [a-z]* \([0-9]*\).*/\1/p' | head -1)
if [ "$got_size" != "$want_size" ]; then
	fail "guest fetched $got_size bytes, want $want_size (is :8099 serving $srvroot? a 404 gives an empty file)"
fi
say "   guest has $guestbin ($got_size bytes)"

# 3. the corpus.  One case per line, no blank lines, no leading/trailing space.
corpus=$(cat <<'EOF'
ls -l 2>&1 | grep foo > out.txt
cmd > out 2>&1
cmd &> all.txt
echo ${x}.c
a=$(date)
cd /foo && make
cp a b || echo fail
echo "hello world"
echo "date is $(echo fixed)"
grep foo 1>&2
EOF
)

say "== e2e: host vs guest translation =="
npass=0; nfail=0
# iterate line by line without a subshell so counters survive
printf '%s\n' "$corpus" | while IFS= read -r line; do printf '%s\n' "$line"; done > /tmp/e2e.corpus
# use a temp file and a plain counter file
: > /tmp/e2e.fail
while IFS= read -r line; do
	[ -n "$line" ] || continue
	hostout=$(printf '%s\n' "$line" | "$here/hostposixrc" 2>/dev/null || true)
	# input via a guest file: avoids every shell-quoting hazard across layers
	"$ctl" "echo $(rcq "$line") > /tmp/posixrc.in" >/dev/null 2>&1
	guestout=$("$ctl" "$guestbin < /tmp/posixrc.in" 2>/dev/null | head -1)
	if [ "$hostout" = "$guestout" ] && [ -n "$guestout" ]; then
		say "   OK   $line  =>  $guestout"
	else
		say "   DIFF $line"
		say "        host : $hostout"
		say "        guest: $guestout"
		echo x >> /tmp/e2e.fail
	fi
done < /tmp/e2e.corpus

if [ -s /tmp/e2e.fail ]; then
	fail "$(wc -l < /tmp/e2e.fail) case(s) diverged"
fi
say "== e2e: PASS (all translations agree on host and guest) =="
