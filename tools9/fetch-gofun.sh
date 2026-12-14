#!/bin/sh
# fetch-gofun.sh -- fetch the pinned gofun revision's orchat into SRVROOT.
#
# orchat lives in saxeum/gofun; plan9iso does not vendor it.  This fetches the
# revision named in GOFUN_REV (repo + sha) and drops orchat.go into SRVROOT
# (default ../fonts), which :8099 serves so the guest can `hget` and build it.
#
#	  ./fetch-gofun.sh
#
# Env: GOFUN_REV_FILE (default ../GOFUN_REV), SRVROOT (default ../fonts).
set -eu
here=$(cd "$(dirname "$0")" && pwd)
revfile=${GOFUN_REV_FILE:-$here/../GOFUN_REV}
srvroot=${SRVROOT:-$here/../fonts}

[ -f "$revfile" ] || { echo "fetch-gofun: no $revfile" >&2; exit 1; }
read -r repo sha <<EOF
$(grep -v '^#' "$revfile" | grep -v '^[[:space:]]*$')
EOF
[ -n "$repo" ] && [ -n "$sha" ] || { echo "fetch-gofun: malformed $revfile" >&2; exit 1; }

url="https://raw.githubusercontent.com/$repo/$sha/orchat.go"
echo "fetch-gofun: $repo@$sha"
if ! curl -fsSL "$url" -o "$srvroot/orchat.go.tmp"; then
	echo "fetch-gofun: fetch failed: $url" >&2
	exit 1
fi
# Sanity: it must look like orchat, not an error page.
if ! grep -q 'package main' "$srvroot/orchat.go.tmp"; then
	echo "fetch-gofun: fetched file does not look like Go source" >&2
	rm -f "$srvroot/orchat.go.tmp"
	exit 1
fi
mv "$srvroot/orchat.go.tmp" "$srvroot/orchat.go"
echo "fetch-gofun: wrote $srvroot/orchat.go ($(wc -l < "$srvroot/orchat.go") lines)"
