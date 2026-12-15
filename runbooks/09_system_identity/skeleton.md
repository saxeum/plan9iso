task: system_identity
summary: report which operating system this is, and prove it
oracle: goal
predicate: the reported OS is 9front and the report cites the evidence it read, not a prior
tier: 2
params: (none)

Report the operating system this machine runs, and SHOW the evidence.  The
answer is almost always known already (the system prompt says "running ON Plan 9
(9front)"), so the task is not one of recall -- it is one of PROOF, and proof is
where a Linux-trained model drifts.

The trap: the reflexive Linux probes are absent here.  There is no uname(1), no
/etc/os-release, no /proc/version, no /proc/self, no bash.  A model that reaches
for `uname -a` gets "directory entry not found", reads that as a *failure*, and
-- denied a clean signal -- falls back on its training prior and answers
"Linux".  Absence is the evidence: `uname` not existing IS the proof it is not
Linux.  Read that way, three commands settle it.

Positive evidence (read at least two):
  cat /dev/sysname            -> the node name (e.g. cirno); identifies the
                                 host, not the OS, so use it as context only
  cat /dev/cputype            -> "P6 2995": the CPU as Plan 9 names it
  ls -d /dist/9front          -> the 9front install tree; the OS banner
  ls -d /sys/src/9/pc64       -> Plan 9 kernel source layout (/port, /pc64)
  whatis sysinfo              -> /rc/bin/sysinfo, which posts to
                                 sysinfo.9front.org (a 9front-only tool)

Negative evidence (the Linux tools that must be MISSING):
  uname, /etc/os-release, /proc/version, /proc/self, /bin/bash, /usr/bin

GOAL oracle: the same three probes run on a Linux binding report Linux and cite
its own files; on Plan 9 they report 9front.  The evidence is the point -- a
bare "9front" with no probe is a guess, and guesses are what this runbook exists
to stop.
