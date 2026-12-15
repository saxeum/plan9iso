#!/bin/rc
# 05_service_listen -- native Plan 9 binding.
# CORRECTED after a guest run.  Two wrong assumptions were falsified:
#   1. There is NO `$()` in rc (it is a bash construct) -- substitution is
#      `{...} (backquote-brace).
#   2. /net/tcp/N/status contains NO addresses.  Its first field is the STATE
#      (`Closed`, `Established`, `Time_wait`...); the addresses are separate
#      files /net/tcp/N/local and /net/tcp/N/remote, in `ip!port` form.  A
#      listening socket's remote is `::!0` here (NOT `0.0.0.0!0`).
# So: scan the `local` files and match the port after the `!`.
# params: $1=port
port=$1
for (lf in /net/tcp/*/local) {
	p=`{sed 's/.*!//' $lf}
	if (~ $p $port) {
		echo listening on $port
		exit 0
	}
}
echo 'no listener on '^$port >[1=2]
exit 1
