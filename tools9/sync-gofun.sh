#!/bin/sh
# sync-gofun.sh -- bring gofun changes made in the guest into the gofun repo.
#
# The guest ~/soper/gofun has no push credentials: it can fetch from GitHub but
# not push.  So the flow is guest -> host -> GitHub:
#
#   1. export the guest's new commits (git/export) over the rev9 channel;
#   2. git am them onto a host clone of saxeum/gofun;
#   3. push the clone;
#   4. bump plan9iso's GOFUN_REV to the new sha and refresh the served copy;
#   5. print the `gofun: saxeum/gofun@<sha>` line for the plan9iso PR body.
#
#	./sync-gofun.sh [-r HOST_CLONE] [-b BASE] [--no-push]
#
#	-r DIR    host clone of saxeum/gofun (default $GOFUN_HOST_REPO or
#	          ~/soper/gofun-repo)
#	-b REF    base the guest changes sit on (default the clone's upstream
#	          front); the script exports guest REF..HEAD
#	--no-push apply and bump locally but do not push (dry-ish run)
#
# Env: GOFUN_REV_FILE (default ../GOFUN_REV), SRVROOT (default ../fonts).
set -eu
here=$(cd "$(dirname "$0")" && pwd)
CTL="${CTL:-$here/rev9ctl}"
GUESTDIR="${GUESTDIR:-/usr/glenda/soper/gofun}"
HOSTREPO="${GOFUN_HOST_REPO:-$HOME/soper/gofun-repo}"
revfile=${GOFUN_REV_FILE:-$here/../GOFUN_REV}
srvroot=${SRVROOT:-$here/../fonts}
BASE=
PUSH=1

while [ $# -gt 0 ]; do
	case $1 in
	-r) HOSTREPO=$2; shift 2 ;;
	-b) BASE=$2; shift 2 ;;
	--no-push) PUSH=0; shift ;;
	*) echo "usage: $0 [-r host-clone] [-b base-ref] [--no-push]" >&2; exit 2 ;;
	esac
done

[ -x "$CTL" ] || { echo "sync-gofun: no rev9ctl at $CTL (run 'make tools')" >&2; exit 1; }
[ -d "$HOSTREPO/.git" ] || { echo "sync-gofun: not a git clone: $HOSTREPO" >&2; exit 1; }

read -r repo pinned <<EOF
$(grep -v '^#' "$revfile" | grep -v '^[[:space:]]*$')
EOF
[ -n "$repo" ] || { echo "sync-gofun: malformed $revfile" >&2; exit 1; }
echo "sync-gofun: repo=$repo pinned=$pinned"

# Guest tip and the base it should be exported on top of.
tip=$("$CTL" "cd $GUESTDIR; git/query heads/front" | tr -d '[:space:]')
[ -n "$tip" ] || { echo "sync-gofun: could not read guest HEAD" >&2; exit 1; }
echo "sync-gofun: guest tip=$tip"

# Base: the pinned sha by default.  If the guest is already at the base there
# is nothing to export.
if [ -z "$BASE" ]; then
	BASE=$pinned
fi
cd "$HOSTREPO"
git fetch origin >/dev/null 2>&1 || true

exported=0
if [ "$tip" = "$BASE" ]; then
	echo "sync-gofun: guest is at the pin; nothing to export"
elif git cat-file -e "$tip^{commit}" 2>/dev/null; then
	# The host clone already has the guest's tip (it was pushed/pulled before);
	# the only thing to do is move the pin onto it.
	echo "sync-gofun: host clone already has guest tip $tip; moving the pin only"
	new=$tip
else
	exported=1
	echo "sync-gofun: exporting $BASE..$tip from the guest"
	tmp=$(mktemp)
	trap 'rm -f "$tmp"' EXIT
	"$CTL" "cd $GUESTDIR; git/export $BASE..$tip" > "$tmp"
	[ -s "$tmp" ] || { echo "sync-gofun: empty export" >&2; exit 1; }

	# Ensure the base is present locally (guest and clone share GitHub history).
	if ! git cat-file -e "$BASE^{commit}" 2>/dev/null; then
		git fetch origin "$BASE" >/dev/null 2>&1 || true
	fi
	git cat-file -e "$BASE^{commit}" 2>/dev/null || {
		echo "sync-gofun: base $BASE not in the host clone; fetch it first" >&2
		exit 1
	}
	git am "$tmp"
	echo "sync-gofun: applied to $HOSTREPO"
fi

new=${new:-$(git rev-parse HEAD)}
if [ "$exported" = 1 ] && [ "$PUSH" = 1 ]; then
	git push origin HEAD:front
	echo "sync-gofun: pushed to $repo front"
fi

# If there was nothing to export and the pin already matches the target, just
# refresh the served copy.
if [ "$exported" = 0 ] && [ "$new" = "$pinned" ]; then
	"$here/fetch-gofun.sh" >/dev/null
	echo "sync-gofun: pin already current at $pinned; served copy refreshed"
	echo
	echo "PR body line:"
	echo "gofun: $repo@$(echo "$pinned" | cut -c1-7)"
	exit 0
fi

# Bump the pin and refresh the served copy.
grep '^#' "$revfile" > "$revfile.tmp"
echo "$repo $new" >> "$revfile.tmp"
mv "$revfile.tmp" "$revfile"
"$here/fetch-gofun.sh" >/dev/null
echo "sync-gofun: pinned $repo@$new (GOFUN_REV + $srvroot/orchat.go)"
echo
echo "PR body line:"
echo "gofun: $repo@$(git rev-parse --short "$new")"
