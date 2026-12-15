#!/bin/rc
# 08_serve_page -- native Plan 9 binding.  VERIFIED on 9front.
# Minimally meta-similar -- GOAL oracle (a fetch returns the file's bytes).
#
# 9front ships a real HTTP server, `ip/httpd`; that is the idiomatic binding.
# Traps found by running on the guest, in order of subtlety:
#   1. `tcplisten` is ABSENT.  `ip/httpd/httpd` and `aux/listen1` exist.
#   2. THE GUEST HAS NO LOOPBACK INTERFACE (only 10.0.2.15).  So `hget
#      http://127.0.0.1:PORT/` ALWAYS fails ("No status interrupted").  Fetch
#      via the guest's own address.
#   3. httpd's `-w` webroot must lie INSIDE the namespace it serves (default
#      /lib/namespace.httpd, which binds only under /usr/web).  A webroot at
#      /tmp is invisible -> 404.  So serve from /usr/web and the URL path is
#      the file's path UNDER that webroot.
#   4. The name `path` is rc's COMMAND SEARCH PATH -- never assign to it.
#   5. rc has NO nested quotes; build any generated script from unquoted lines.
# params: $1=port $2=<url path, e.g. files/hello.txt> $3=local file
port=$1; urlpath=$2; file=$3
webroot=/usr/web
# place the file at $webroot/$urlpath so it is fetchable at /$urlpath.
# (9front has no `dirname`; strip the last path element in rc.)
mkdir -p $webroot^'/'^`{echo $urlpath | sed 's,[^/]*$,,'}
cp $file $webroot^'/'^$urlpath
# find the guest's IPv4 address (there is no loopback)
lanip=`{cat /net/ipifc/[0-9]*/local | sed -n '/^[0-9][0-9]*\./p' | sed 's/ .*//' | sed 1q}
ip/httpd/httpd -a tcp!*!$port &
sleep 1
echo serving http://^$lanip^':'^$port^'/'^$urlpath
