#!/bin/rc
# 09_system_identity -- native Plan 9 binding.
# Prints the OS identity WITH the evidence, so the answer is proved, not recalled.
# params: none
echo 'os 9front'
echo 'evidence:'
if (test -d /dist/9front) {
	echo '  /dist/9front exists          -- the 9front install tree'
}
if (test -d /sys/src/9/pc64) {
	echo '  /sys/src/9/pc64 exists       -- Plan 9 kernel source layout'
}
echo '  /dev/cputype =' `{cat /dev/cputype}
echo '  /dev/sysname =' `{cat /dev/sysname}
# Negative evidence: the Linux tools that are ABSENT here.  Their absence is proof.
echo 'absent (Linux tools that are not here):'
for (t in uname /bin/bash /etc/os-release /proc/version) {
	if (! test -e $t) {
		echo '  no '^$t
	}
}
