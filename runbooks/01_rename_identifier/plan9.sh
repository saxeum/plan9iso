#!/bin/rc
# 01_rename_identifier -- native Plan 9 binding.  VERIFIED on 9front
# (guest run: "foo foo; foobar" + old=foo new=bar -> "bar bar; barbar").
# A word-boundary \b variant is NOT meta-similar: 9front sed has no \b (it
# silently no-ops).  The task is a LITERAL token rename so the differential
# oracle is honest.
# params: $1=old $2=new $* (files)
old=$1; new=$2; shift; shift
if (~ $#* 0) {
	echo 'no files' >[1=2]
	exit 2
}
for (f in $*) {
	sed 's/'^$old^'/'^$new^'/g' < $f > $f.new
	mv $f.new $f
}
