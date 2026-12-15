task: rename_identifier
summary: rename a literal token across a set of files
oracle: differential
predicate: every file, byte-for-byte, matches the reference tree
tier: 1
params: old, new, files

Rename a symbol across a set of files.  Meta-similar: both systems edit
files in place (Linux `sed -i`, Plan 9 `sam -d`/`sed`), so the Linux binding is
the reference for the Plan 9 one -- a DIFFERENTIAL oracle (rule 3).
