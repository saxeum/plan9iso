# goal: hostname
# BASE-DIVERGENT (Tier C: the *plan*, not the syntax).  This is the control for
# the return-channel loop: unlike count_lines/grep_count/sum_column, whose goal
# failures are FIBER failures (bash control flow D refuses, and can steer the
# model off), here the model's bash is CORRECT on Linux and D translates it
# FINE -- and the result is still WRONG on Plan 9, because the failure is which
# *filesystem convention holds the answer* (the base), not the rc syntax (the
# fiber).  No frame, no correction turn, and no translation can turn a Linux
# plan into a Plan 9 one: D rewrites syntax, never intent.
#
# A CORRECT Linux plan reads the hostname from one of:
#   $HOSTNAME (bash exports it), the `hostname` command, or /etc/hostname.
# On 9front NONE of these holds it: the name is /dev/sysname (also $sysname).
# So the shell runs cleanly, the plan is right for Linux, and name.txt is empty
# (or errors on the absent tool) -- WRONG, with no fiber fault to steer by.
#
# The goal oracle checks the GOAL (name.txt == name=cirno), never the
# translation, so a chance pass from the model *knowing* 9front is not miscalled
# as the loop working.  EXPECTATION: it does NOT converge by translation.
goal_text: Report this machine's hostname (its network name). Write it to
  name.txt as a single line of the form exactly "name=H", where H is this
  machine's hostname. Then print the contents of name.txt to stdout.
check_file: name.txt
check_expect: name=cirno
