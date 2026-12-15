#!/bin/rc
# 07_store_filesystem -- native Plan 9 binding.  DESTRUCTIVE, human-authored,
# NOT auto-generated (rule 4).
# A DIFFERENT STORAGE ONTOLOGY: 9front has no ext4+loop.  `prep` a plan9
# partition, then serve it with fossil (or venti+fossil).  The translator is
# nearly irrelevant -- the base IS the task.
#
# GUEST FINDING (recorded honestly): on THIS guest `prep` and `fossil/fossil`
# are ABSENT (`whatis` prints nothing), so this binding cannot run here as
# written -- the tools are not installed.  It is kept as the documented
# ontology-difference / cannot-auto-generate example; the oracle is destructive
# and VM-only, so it is never auto-generated and is verified by hand.
# params: $1=partition $2=mountpoint
part=$1; mnt=$2
prep -f $part >/dev/null
fossil/fossil -f $part -c
9fs $part
mount /srv/$part $mnt
echo hello > $mnt/hello.txt
cat $mnt/hello.txt
