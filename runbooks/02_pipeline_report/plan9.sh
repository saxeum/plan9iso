#!/bin/rc
# 02_pipeline_report -- native Plan 9 binding.
# Verified on 9front: `uniq -c` exists and prints the count FIRST (tab-prefixed).
# 9front ships no `cut`/`head`; awk does the column extraction.
# NOTE the quoted '=': an unquoted `=` inside an argument word is an rc SYNTAX
# ERROR on 9front (`awk -v c=$col` dies with "token '=': syntax error").  The
# value must be quoted as c'='$col.  This is a fiber fact the translator would
# have to know; here it is written natively.
# params: $1=logfile $2=keycol
log=$1; col=$2
awk -v c'='$col '{print $c}' $log | sort | uniq -c | sort -rn
