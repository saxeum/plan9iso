#!/bin/sh
# flexdiff.sh -- flex the POSIX/rc surface by *comparing behaviour*.
#
# For each corpus line: run it under bash, run the translated rc under rc, and
# compare exit success/failure and combined output.  A divergence is a bug in
# the translator (or a documented, intentional gap).  This is stricter than
# flex.sh, which only checks the translation is produced.
#
#   ./tests/flexdiff.sh [-v] [corpus]
#
# Stub commands live in a scratch dir so nothing has side effects.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
top=$(dirname "$here")
bin=${POSIXRC:-$top/posixrc}
[ -x "$bin" ] || ( cd "$top" && go build -o "$bin" ./cmd/posixrc )
corpus=${2:-$here/flex.corpus}
verbose=${1:-}
rc=${RC:-/usr/lib/plan9/bin/rc}
sandbox=$(mktemp -d); trap 'rm -rf "$sandbox"' EXIT
for c in a b c cmd tee date ls cat env echo true false; do
	printf '#!/bin/sh\ncase "$1" in *) ;; esac\nexit 0\n' > "$sandbox/$c"; chmod +x "$sandbox/$c"
done
printf 'hello\n' > "$sandbox/in.txt"; printf 'x\n' > "$sandbox/a.go"

runcase() { # $1=shell-kant $2=command
	( cd "$sandbox" && env -i PATH="$sandbox:/usr/bin:/bin" HOME=/tmp "$@" 2>&1; echo "|exit=$?" )
}

agree=0; differ=0; refused=0; error=0
printf '%-46s %-8s %s\n' "INPUT" "STATE" "DIVERGENCE"
printf -- '-------------------------------------------------------------------------------\n'
while IFS= read -r line; do
	case "$line" in ''|\#*) continue ;; esac
	# NB: `$(...)` under `set -e` aborts when the command exits non-zero, and
	# posixrc exits 3 on a refusal -- so run it with the status protected.
	trans=$("$bin" "$line" 2>&1) && tst=0 || tst=$?
	if [ "$tst" = 3 ]; then refused=$((refused+1)); printf '%-46s %-8s %s\n' "$line" "REF" "$trans"; continue; fi
	if [ "$tst" != 0 ]; then error=$((error+1)); printf '%-46s %-8s %s\n' "$line" "ERR" "$trans"; continue; fi
	# bash behaviour
	# NB: </dev/null on the inner shells -- otherwise a command that reads
	# stdin (cat, a pipe) eats the corpus the while-loop is reading.
	bout=$( { cd "$sandbox" && bash -c "$line" </dev/null 2>&1; echo "|exit=$?"; } || true )
	rout=$( { cd "$sandbox" && "$rc" -c "$trans" </dev/null 2>&1; echo "|exit=$?"; } || true )
	if [ "$bout" = "$rout" ]; then
		agree=$((agree+1))
		[ "$verbose" = "-v" ] && printf '%-46s %-8s %s\n' "$line" "ok" "$trans"
	else
		differ=$((differ+1))
		printf '%-46s %-8s\n' "$line" "DIFF"
		printf '      rc          : %s\n' "$trans"
		printf '      bash  = %-30s\n' "$(printf '%s' "$bout" | tr '\n' '|')"
		printf '      rc    = %-30s\n' "$(printf '%s' "$rout" | tr '\n' '|')"
	fi
done < "$corpus"
printf -- '-------------------------------------------------------------------------------\n'
printf 'agree=%d  differ=%d  refused=%d  errored=%d\n' "$agree" "$differ" "$refused" "$error"
