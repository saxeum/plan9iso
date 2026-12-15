task: process_observe
summary: report a process's state by pid
oracle: goal
predicate: the reported state matches the state of a known spawn
tier: 2
params: pid

Report the state of a process by pid.  The Tier-C case made a runbook: Linux
reads `/proc/N/stat` (field 3), Plan 9 reads `/proc/N/status` (the file that IS
the state; there is `wait`-to-reap, but no reap-file to read).  The two object
models differ, so a bash-shaped plan can reach `/proc/self` and find nothing --
translation cannot fix it.  GOAL oracle: the state matches a known spawn.
