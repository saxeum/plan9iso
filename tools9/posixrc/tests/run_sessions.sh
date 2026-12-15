#!/bin/bash
# run_sessions.sh -- run every mode-2 session in the live 9term, in order,
# clearing the 9term first so the run is readable top to bottom.  Each session
# runs real rc, does real work, and prints PASS/FAIL from further rc checks.
#
#   ./tests/run_sessions.sh [session.rc ...]   # default: tests/sessions/*.rc
#
# The full transcript is echoed to stdout and left in $LOG (default
# /tmp/sessions.log).
export PLAN9=/usr/lib/plan9
# run on a private display so devdraw's pointer grab cannot reach the real
# mouse; start one with tests/9term_vnc.sh.  Override with RCDISPLAY.
export DISPLAY=${RCDISPLAY:-:5}
here=$(cd "$(dirname "$0")" && pwd)
LOG=${LOG:-/tmp/sessions.log}

W=$(xdotool search --class 9term 2>/dev/null | head -1)
[ -n "$W" ] || { echo "run_sessions: no 9term window" >&2; exit 1; }

# clear the 9term: many blank lines push old output off the top
xdotool windowactivate --sync "$W" >/dev/null 2>&1
for i in $(seq 1 40); do xdotool key --clearmodifiers Return; done
sleep 0.3

sessions=${*:-"$here"/sessions/*.rc}
: > "$LOG"
for s in $sessions; do
  "$here/run_session.sh" "$s" 2>&1 | tee -a "$LOG"
  echo | tee -a "$LOG"
done
echo "transcript: $LOG"
