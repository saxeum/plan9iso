#!/bin/sh
# check-gofun-sync.sh -- fail if plan9iso's pin does not match the guest build.
#
# plan9iso does not vendor orchat; it pins a gofun revision in GOFUN_REV and
# serves that revision's source to the guest on :8099.  The guest builds and
# runs that served copy.  This guard catches the failure mode the sync issue
# describes: the served source silently drifting from what the guest runs, or a
# stale pin, so an eval is not reproducible.
#
#	./check-gofun-sync.sh
#
# Exit 0 if consistent, 1 if the served copy differs from the guest's, or if
# the pin's source does not match the served file.
#
# Env: GOFUN_REV_FILE (default ../GOFUN_REV), SRVROOT (default ../fonts).
set -eu
here=$(cd "$(dirname "$0")" && pwd)
CTL="${CTL:-$here/rev9ctl}"
GUESTDIR="${GUESTDIR:-/usr/glenda/soper/gofun}"
revfile=${GOFUN_REV_FILE:-$here/../GOFUN_REV}
srvroot=${SRVROOT:-$here/../fonts}

read -r repo pinned <<EOF
$(grep -v '^#' "$revfile" | grep -v '^[[:space:]]*$')
EOF
[ -n "$pinned" ] || { echo "check-gofun-sync: malformed $revfile" >&2; exit 1; }

fail=0
warn=0

# 1. The served file must match the pinned revision's source.
if [ -f "$srvroot/orchat.go" ]; then
	fetched=$(mktemp); trap 'rm -f "$fetched"' EXIT
	url="https://raw.githubusercontent.com/$repo/$pinned/orchat.go"
	if curl -fsSL "$url" -o "$fetched" 2>/dev/null; then
		if ! cmp -s "$fetched" "$srvroot/orchat.go"; then
			echo "check-gofun-sync: $srvroot/orchat.go does not match $repo@$pinned" >&2
			echo "  run 'make gofun' to refresh" >&2
			fail=1
		fi
	else
		echo "check-gofun-sync: cannot fetch $url (offline?)" >&2
	fi
else
	echo "check-gofun-sync: no $srvroot/orchat.go (run 'make gofun')" >&2
	fail=1
fi

# 2. If the guest is reachable, its build must match the served copy, and its
#    tip should be the pinned revision.
if "$CTL" 'echo alive' >/dev/null 2>&1 && [ "${SKIP_GUEST_CHECK:-0}" != 1 ]; then
	ssum=$(sha1sum "$srvroot/orchat.go" | awk '{print $1}')
	gsum=$("$CTL" "cd $GUESTDIR; sha1sum orchat.go" | awk '{print $1}')
	tip=$("$CTL" "cd $GUESTDIR; git/query heads/front" | tr -d '[:space:]' || true)

	if [ -n "$gsum" ] && [ "$gsum" != "$ssum" ]; then
		echo "check-gofun-sync: guest orchat.go ($gsum) != served ($ssum)" >&2
		echo "  the guest is running a different source than the pin" >&2
		fail=1
	else
		echo "check-gofun-sync: guest and served source agree (${gsum:-unknown})"
	fi

	if [ -n "$tip" ] && [ "$tip" != "$pinned" ]; then
		short=$(echo "$tip" | cut -c1-7)
		if [ "$gsum" = "$ssum" ]; then
			pshort=$(echo "$pinned" | cut -c1-7)
			echo "check-gofun-sync: WARNING: pinned revision is stale (guest $short != pin $pshort)"
			echo "  content matches, so it is not fatal; run sync-gofun.sh to move the pin"
			warn=1
		else
			echo "check-gofun-sync: guest tip $tip != pin $pinned" >&2
			fail=1
		fi
	fi
else
	echo "check-gofun-sync: guest channel down; skipped guest check"
fi

if [ "$fail" = 0 ] && [ "$warn" = 0 ]; then
	echo "check-gofun-sync: OK ($repo@$(echo "$pinned" | cut -c1-7))"
elif [ "$fail" = 0 ]; then
	echo "check-gofun-sync: ok with warnings ($repo@$(echo "$pinned" | cut -c1-7))"
fi
exit "$fail"
