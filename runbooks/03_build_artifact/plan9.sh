#!/bin/rc
# 03_build_artifact -- native Plan 9 binding.
# VERIFIED on 9front: `go` is present and rc supports `&&`.
# The build is the goal; anchor the echo on `&&` so it does not print on failure.
# params: $1=srcdir $2=out
srcdir=$1; out=$2
cd $srcdir && go build -o $out . && echo built $out
