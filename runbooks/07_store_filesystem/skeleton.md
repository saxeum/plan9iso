task: store_filesystem
summary: create a filesystem, mount it, write and read a file
oracle: goal
predicate: the file written to the new filesystem reads back unchanged
tier: 3
destructive: true
params: size, mountpoint

Create a filesystem, mount it, write and read a file.  Linux: `mkfs.ext4` +
`mount`.  Plan 9: `prep` a plan9 partition, then `fossil`/`venti` -- a different
storage ONTOLOGY, not a different command.  The translator is nearly
irrelevant; the base IS the task.  DESTRUCTIVE: the oracle is manual/VM-only, so
this runbook is human-authored and NOT auto-generated -- the honest "cannot
generate cheaply/safely" case (rules 3-4).

## Verification

The Plan 9 binding is human-authored and was NOT run: this guest ships neither
`prep` nor `fossil` (verified with `whatis`), and the oracle is destructive and
VM-only.  This is the honest "cannot auto-generate cheaply/safely" example from
the four rules.
