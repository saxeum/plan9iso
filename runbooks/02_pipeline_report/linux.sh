#!/bin/bash
# 02_pipeline_report -- native Linux binding.
# params: $1=logfile $2=keycol (1-based)
set -eu
log=${1:?log}; col=${2:?col}
cut -d' ' -f"$col" "$log" | sort | uniq -c | sort -rn
