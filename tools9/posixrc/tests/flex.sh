#!/bin/sh
# flex.sh -- flex the POSIX/rc surface and report where the translator breaks.
#
# For each corpus line, run it through the translator and classify:
#   OK    translated to rc
#   REF   refused (outside the subset) -- fail-loud by design, exit 3
#   ERR   errored (a real bug: neither a translation nor a clean refusal)
# With -v, also run the translation through the host rc *in a sandbox* (stub
# commands on PATH) and flag lines the rc parser rejects -- i.e. translations
# that are not valid rc.
#
#   ./tests/flex.sh [-v] [corpus]
set -eu
here=$(cd "$(dirname "$0")" && pwd)
top=$(dirname "$here")
bin=${POSIXRC:-$top/posixrc}
[ -x "$bin" ] || ( cd "$top" && go build -o "$bin" ./cmd/posixrc )
corpus=${2:-$here/flex.corpus}
verbose=${1:-}
rc=${RC:-/usr/lib/plan9/bin/rc}
sandbox=$(mktemp -d)
trap 'rm -rf "$sandbox"' EXIT
# stubs so a translation "runs" without side effects; names used in the corpus
for c in a b c cmd tee cat date ls echo env true false; do
	printf '#!/bin/sh\nexit 0\n' > "$sandbox/$c"; chmod +x "$sandbox/$c"
done

ok=0; ref=0; err=0; bad=0
printf '%-50s %-4s %s\n' "INPUT" "ST" "TRANSLATION / REASON"
printf -- '-------------------------------------------------------------------------------\n'
while IFS= read -r line; do
	case "$line" in ''|\#*) continue ;; esac
	out=$("$bin" "$line" 2>&1) && st=0 || st=$?   # status protected: posixrc
	# exits 3 on a refusal, which `set -e` would otherwise abort on
	case "$st" in
		0) state=OK;  ok=$((ok+1)) ;;
		3) state=REF; ref=$((ref+1)) ;;
		*) state=ERR; err=$((err+1)) ;;
	esac
	shown=$(printf '%s' "$out" | tr '\n' '\266')
	printf '%-50s %-4s %s\n' "$line" "$state" "$shown"
	if [ "$verbose" = "-v" ] && [ "$state" = OK ]; then
		perr=$( cd "$sandbox" && PATH="$sandbox:$PATH" printf '%s\n' "$out" \
			| PATH="$sandbox:$PATH" "$rc" 2>&1 >/dev/null | grep -iE 'syntax|token|parse|unexpected' || true )
		if [ -n "$perr" ]; then
			printf '  %-48s !! rc rejects: %s\n' "" "$perr"; bad=$((bad+1))
		fi
	fi
done < "$corpus"
printf -- '-------------------------------------------------------------------------------\n'
printf 'translated=%d  refused=%d  errored=%d  invalid-rc=%d\n' "$ok" "$ref" "$err" "$bad"
[ "$err" = 0 ]
