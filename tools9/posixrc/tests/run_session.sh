#!/bin/bash
# run_session.sh -- run an rc session *in the live 9term* and stream its output
# both to the terminal (a tee, so you can watch it) and to a capture file the
# host reads back.  Testing mode 2: rc commands run for real and their effects
# are checked by further rc commands -- not by scraping pixels.
#
#   ./tests/run_session.sh tests/sessions/01_file_edit.rc
export PLAN9=/usr/lib/plan9
# run on a private display so devdraw's pointer grab cannot reach the real
# mouse; start one with tests/9term_vnc.sh.  Override with RCDISPLAY.
export DISPLAY=${RCDISPLAY:-:5}
sess=${1:?usage: run_session.sh <session.rc>}
sess=$(cd "$(dirname "$sess")" && pwd)/$(basename "$sess")
W=$(xdotool search --class 9term 2>/dev/null | head -1)
[ -n "$W" ] || { echo "run_session: no 9term window" >&2; exit 1; }
cap=/tmp/session.cap; : > "$cap"
xdotool windowactivate --sync "$W" >/dev/null 2>&1
# rc runs the session; its output goes through `tee` to $cap AND to the
# terminal, and the exit status is appended.  An outer error-catch keeps the
# 9term at a prompt even if the session hits a parse error.
xdotool type --clearmodifiers --delay 10 -- "{ rc $sess } | tee $cap; echo DONE-\$status >> $cap"
xdotool key --clearmodifiers Return
for i in $(seq 1 120); do
  grep -q '^DONE-' "$cap" 2>/dev/null && break
  sleep 0.5
done
echo "===== session: $(basename "$sess") ====="
cat "$cap"
