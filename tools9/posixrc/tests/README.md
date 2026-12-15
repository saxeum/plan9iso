# posixrc tests

Two kinds of test, deliberately kept apart.

## Mode 1 — static: POSIX in, rc text out

The translator is a pure function; test it as one.

- `flex.corpus` + `flex.sh` — a corpus of POSIX/bash constructs.  Each line is
  classified **OK** (translated), **REF** (refused, fail-loud, exit 3) or
  **ERR** (a real bug).  With `-v`, each translation is fed to the host `rc` to
  confirm it is *valid rc*.
- `flexdiff.sh` — **differential**: run the line under bash and the translation
  under rc, compare output and exit status.  A divergence is a behavioural bug.
- `../bugs_test.go`, `../rc_test.go` — per-construct regressions in Go.

## Mode 2 — live: rc *runs*, and its effects are checked by more rc

Here the rc is not text to compare — it is **run in a live `9term`**, does real
work (creates files, edits with `sam`, builds and runs a program), and the
*effect* is verified by *further rc commands*.  Nothing is scraped from pixels:
the session's output goes through `tee` to a file the host reads back, and you
can also watch it in the 9term.

- `sessions/*.rc` — session scripts, one scenario each.  They print
  `PASS`/`FAIL` from rc's own checks (`if (~ \`{cat file} want) ...`).
- `run_session.sh SESSION` — run one session in the 9term, stream its output.
- `run_sessions.sh [SESSION...]` — run all (default `sessions/*.rc`), clearing
  the 9term first.  Transcript also at `/tmp/sessions.log`.
- `run_both.sh 'bash cmd' 'want'` — **both modes at once**: translate the bash
  command (mode 1), run the resulting rc in the 9term (mode 2), verify the
  effect by rc.  Contract: the bash command writes its result to `$OUT`.

### Requirements

A running `9term` with `rc` on `$DISPLAY` (see `../9term-demo.sh` to start one),
`xdotool`, and on the host PATH: `sam`, `sed`, `go`.  The 9term runs rc on the
host's filesystem, so `sam -d` edits host files (a small edit script on stdin:
`/pat/c/repl`, `w file`, `b file` to switch files, `q`).

### rc idioms these sessions rely on

Worth stating, because they trip up POSIX habits (they tripped up these very
session scripts first):

- no `else` — only `if (cmd) {...}` and `if not {...}`, and **`if not` must
  directly follow its `if(...)`.**
- `for(name in list) cmd`, not `for x in list; do ...`.
- no `$(( ))`; count with `$#list` or `expr`.
- no here-docs; build a file with a `{ echo ...; echo ... } > file` block.
- `~\`{cmd}` for output; `if (~ \`{cat f} want)` for a string compare.
- `sed -n 2p` to print *just* line 2 (`2q` means "through line 2").
