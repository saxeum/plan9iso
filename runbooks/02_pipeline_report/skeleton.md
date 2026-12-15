task: pipeline_report
summary: read a log, count by key, emit a sorted report
oracle: differential
predicate: the report bytes are identical to the reference
tier: 1
params: logfile, keycol

Read a log, count occurrences by a key column, emit a sorted report.
Meta-similar in shape (`sort`/`uniq -c`), but 9front ships no `head`/`cut`, so
the Plan 9 binding must use what it has -- the FIBER differs while the RESULT
does not.  DIFFERENTIAL oracle (same bytes).
