#!/bin/bash
# 03_build_artifact -- native Linux binding.
# params: $1=srcdir $2=out
set -eu
srcdir=${1:?src}; out=${2:?out}
( cd "$srcdir" && go build -o "$out" . )
echo "built $out"
