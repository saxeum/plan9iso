#!/bin/bash
# 09_system_identity -- native Linux binding.
# Prints the OS identity WITH the evidence, mirroring the Plan 9 binding's shape.
# params: none
set -eu
echo "os $(. /etc/os-release 2>/dev/null && echo "$PRETTY_NAME" || uname -s)"
echo 'evidence:'
[ -r /etc/os-release ] && echo "  /etc/os-release exists       -- the Linux release file"
[ -d /proc ]           && echo "  /proc exists                 -- the proc filesystem"
echo "  uname -s = $(uname -s)"
[ -x /bin/bash ]       && echo "  /bin/bash exists             -- the Linux shell"
