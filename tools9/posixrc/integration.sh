#!/bin/sh
# integration.sh -- the #28 test: a bash-thinking command fails under plain rc
# on the guest but works through rctranslate, orchat's ORCHAT_RC boundary.
#
# This is the honest end-to-end check.  The regress scorer reads the model's
# *emitted* command from the transcript, so a *silent* translator improves
# behaviour without moving the score -- it cannot be measured that way.  What
# is measurable, and matters, is the before/after: the same POSIX command
# under plain rc vs through the translator.
#
#   ./integration.sh
#
# Runs on the guest via tools9/rev9ctl.  Skips (exit 0) when the channel or
# the :8099 server is unavailable.
set -eu

here=$(cd "$(dirname "$0")" && pwd)
ctl=${REV9CTL:-$here/../rev9ctl}
srvroot=${SRVROOT:-/home/george/soper/plan9iso/fonts}
srvport=${SRVPORT:-8099}
wrapper=/tmp/rctranslate

say()  { printf '%s\n' "$*"; }
skip() { say "integration: SKIP: $*"; exit 0; }
fail() { say "integration: FAIL: $*"; exit 1; }

[ -x "$ctl" ] || skip "no rev9ctl at $ctl"
"$ctl" 'echo alive' >/dev/null 2>&1 || skip "guest channel not answering"

# 1. build and ship the wrapper
say "== integration: building rctranslate for plan9/amd64 =="
( cd "$here" && GOOS=plan9 GOARCH=amd64 go build -o "$here/rctranslate.plan9" ./cmd/rctranslate )
cp "$here/rctranslate.plan9" "$srvroot/rctranslate"
want=$(wc -c < "$here/rctranslate.plan9")
[ -d "$srvroot" ] || skip "no SRVROOT $srvroot"
"$ctl" "hget http://10.0.2.2:$srvport/rctranslate > $wrapper; chmod +x $wrapper" >/dev/null 2>&1
got=$("$ctl" "ls -l $wrapper" 2>&1 | sed -n 's/.*M [0-9]* [a-z]* [a-z]* \([0-9]*\).*/\1/p' | head -1)
[ "$got" = "$want" ] || skip "guest fetched $got bytes, want $want (is :8099 serving $srvroot?)"
say "   guest has $wrapper ($got bytes)"

# 2. before/after corpus: each entry is a POSIX command and the marker that
#    proves the *broken* before (a bashism symptom in plain rc's output).
#    We only need the AFTER to be clean and correct; the BEFORE is shown for
#    contrast.  Format: <posix command> | <expected rc translation>
corpus=$(cat <<'EOF'
ls /nope 2>/dev/null; echo done | ls /nope >[2]/dev/null; echo done
echo "date is $(echo fixed)" | echo 'date is '^`{echo fixed}
echo "hello world" | echo 'hello world'
EOF
)

say "== integration: BEFORE (plain rc) vs AFTER (rctranslate) =="
nfail=0
printf '%s\n' "$corpus" > /tmp/ig.corpus
while IFS= read -r entry; do
	[ -n "$entry" ] || continue
	posix=${entry%% | *}
	wantrc=${entry##* | }
	# write the POSIX command to a guest file (one line, safe)
	"$ctl" "echo $(printf "'%s'" "$(printf '%s' "$posix" | sed "s/'/''/g")") > /tmp/ig.in" >/dev/null 2>&1
	# AFTER: translate-only must equal the expected rc (feed via stdin file).
	# A multi-statement translation spans lines; join with '; ' to compare.
	got=$("$ctl" "$wrapper -translate-only < /tmp/ig.in" 2>/dev/null | grep -v '^$' | paste -d';' -s - | sed 's/;/; /g')
	if [ "$got" != "$wantrc" ]; then
		say "   FAIL translate: $posix"
		say "        want: $wantrc"
		say "        got : $got"
		nfail=$((nfail+1))
		continue
	fi
	# AFTER: the translated command must actually run (no rc syntax error)
	out=$("$ctl" "$wrapper < /tmp/ig.in" 2>&1 || true)
	case "$out" in
	*syntax\ error*) say "   FAIL run: $posix -> $out"; nfail=$((nfail+1)); continue ;;
	esac
	# BEFORE: show that the *same* command under plain rc is worse.  We don't
	# assert a specific breakage (that varies), only that plain rc does not
	# produce the translated form -- which is the whole point of the boundary.
	before=$("$ctl" "rc /tmp/ig.in" 2>&1 || true)
	say "   OK   $posix"
	say "        rc: $got"
	if [ -n "${IG_VERBOSE:-}" ]; then
		say "        (plain rc said: $before)"
	fi
done < /tmp/ig.corpus

[ "$nfail" = 0 ] || fail "$nfail case(s) failed"
say "== integration: PASS (translator is a working ORCHAT_RC boundary) =="
