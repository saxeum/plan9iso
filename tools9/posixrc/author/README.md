# Level 6 — the agent as author

Levels 1–5 handed the harness a bash program that a **human** wrote.  This level
changes exactly one variable: the bash now comes from an **agent**.

An `orchat` worker in the guest is given only the **goal** — a sentence of
intent, no code.  It must author the bash itself.  Everything downstream is
unchanged and taken from the earlier levels:

    goal text ──▶ orchat (guest) authors bash
                     │
                     ▼
              posixrc (the boundary, D1)      ← Levels 1–3 tested this
                     │
                     ▼
              rc runs on 9front (the oracle)  ← Level 5 tested this
                     │
                     ▼
              the goal's own check passes?    ← this level tests the AGENT

Authorship is the one new input, and it is **verified, never trusted**: the
goal's `check_file`/`check_expect` is read back from the guest and compared.  A
pretty script that does not meet the goal scores FAIL.

This is the level the whole project is *for*: an agent whose native competence
is POSIX, thinking in bash, driving Plan 9 through a deterministic boundary.
Levels 1–5 proved the boundary.  This level tests the agent, **with the
boundary held fixed** — so a failure here is not the translator's fault, and a
pass is not the translator's credit.

## The two axes

| axis | question | how |
|------|----------|-----|
| **8** authored bash translated | did the boundary accept the agent's script *as a unit*? | translate the whole script once; a refusal refuses all of it |
| **9** goal met under boundary | did the assembled rc actually satisfy the goal? | read the goal's output file back from the guest |

Axis 8 is a *translator* measure on agent-written input — closer to Levels 1–3,
but on the distribution an agent actually produces.  Axis 9 is the end-to-end
verdict and the one that matters.

## The one place the guest's identity must NOT leak

The authoring agent must be a **plain bash author**.  But `orchat`'s *default*
system prompt tells the model it is running on Plan 9 and to distrust its bash
priors — which derails the exact behaviour this level measures.  So the harness
passes a neutral `-system` prompt ("you are a POSIX bash author on Linux") and
lets the boundary, not the model, handle the Plan 9 transition.  That the model
*then* reasons about Plan 9 anyway is itself a finding (see below).

## Running

```sh
./author/run_author.sh author/goals/count_lines.spec   # one goal
./author/run_authors.sh                                # every goal, one line each
```

Env: `POSIXRC`, `REV9CTL`, `SRVROOT`, `SRVPORT`, `MODEL`, `ROUNDS`, `KEEP=1`.

A goal is a small `.spec` file: `goal_text` (multi-line, indented), a `seed`
input file, and a `check_file`/`check_expect` pair — the goal's own oracle.

## What this level found

### 1. The agent authors for Linux and reaches *past the boundary*

Every goal was solved with stock GNU/Linux idioms — `printf '…\n'`, `set -eu`,
`grep -c`, `awk 'END{…}'`.  The boundary translated the *syntax* faithfully, and
the scripts still failed, because the **names are not on 9front**:

| authored idiom | boundary output | guest result |
|----------------|-----------------|--------------|
| `printf 'count=%s\n' "$n"` | `printf 'count=%s\n' $"n` | `printf: directory entry not found` |
| `set -eu` | `set -eu` | `set: directory entry not found` |

This is a *base* failure, not a fiber failure — the same shape as `14_plan9_native`
and exactly what Levels 1–5 predicted: once the syntax is handled, what remains
is the **plan**.  The boundary cannot fix it, because `printf` is a *name*, not
a *form* of syntax; mapping it would need intent (does `%s` mean a string? a
list?) — precisely the semantics the boundary is designed to refuse.

It is measurable evidence for the #30 switch signal: an agent on the POSIX side
of the seam writes plans whose *nouns* are Linux.  Translating harder does not
help; the answer is a **runbook** for the task, or a boundary-level alias table
for the handful of universal names (`printf`→`echo`+format, `set -e`→`~ $status 0`).

### 2. `if`/loops are refused as a unit — and that is correct

`grep_count`'s script included `if [ ! -r log.txt ]; then … fi`.  With the
whole-script translation the boundary **refused the entire script** (exit 3), so
nothing ran — the "fail loud" contract working.  But it also shows the cost of
unit-refusal: one guard clause sinks an otherwise-fine script.  The agent has no
way to know the guard was unnecessary; a *rephrase-and-retry* loop (Level-3
style) is the missing recovery here.

### 3. The agent reasons about Plan 9 unprompted

Even with the neutral system prompt, the model repeatedly *said* "this machine
is Plan 9, there is no bash here" and offered rc.  Its wrong base is not
ignorance — it *knows*, and its priors still win at generation time.  That is
the override gap the deterministic boundary exists to bridge, demonstrated at
the authoring level rather than the execution level.

## Harness bug found and fixed en route

`cmd/posixrc`'s stdin path read **one line** (`bufio.Scanner` + a single
`Scan()`).  A script piped in was therefore **silently truncated to its first
statement** — the worst failure mode for a tool whose contract is "fail loud,
never guess".  It now reads all of stdin and translates the whole file.  This is
why axis 8 is stated per-*script*: the unit of authorship is a script, and each
statement must be seen in context.

## The guest-clock trap (an operational hazard worth naming)

`orchat` in the guest failed every round with a TLS error —

    tls: failed to verify certificate: x509: certificate has expired or is not
    yet valid: current time … is before …

— because 9front's default `TIMESYNCARGS=-rLa1000000` tells `timesync(8)` the
**RTC holds local time**, while QEMU is launched with `-rtc base=utc`.  The two
disagree by the host zone offset (~10h here), so `timesync` kept rewriting
`/dev/time` *slow*, the TLS clock-skew check failed, and the authoring produced
nothing — **silently**, because the harness pipes the worker's stderr to a file.
`run_author.sh` now repairs this before authoring (`guest_clock_fix`: kill the
mis-parameterised `timesync`s, start one with `-r`, set both clocks).

---

# Level 7 — the return channel, in the loop (#31)

Level 6 is one-shot: author bash → D → run → report, and stop.  When the goal
fails, a human reads the rc error and hand-corrects — the **paste-back spiral**.
Level 7 closes the loop as a **pivot**: both model turns read rc and write
**bash** (the dense direction), D — never the model — writes the rc that runs,
and the goal oracle is the only verdict.

    author bash -> D -> rc -> run -> FAIL/REFUSED
        -> [model: read rc error, write bash]   (dense direction)
        -> D -> rc -> run -> ...

See `internal/returnchan` for the three-part frame and the invariant
(*translation proposes, the oracle decides*), and `author/returnchan.sh` for the
harness.

## Measured: turns-to-goal

Guest `saxeum/gofun@1df3927`, host `9300441`, `deepseek`.

| goal | kind | turns | shape |
|------|------|------:|-------|
| `sum_column` | fiber | 1 | awk one-liner |
| `count_lines` | fiber | 4 | refusal ×3 → model drops bash `while` for `wc -l` |
| `grep_count` | fiber | 4 | refusal ×3 → then `grep -c` |
| `hostname` | **base** | — | **does not converge** (see below) |

## The fiber loop converges; the base loop does not

The three fiber goals share one spiral: the model reaches for bash control flow
(`while`/`case`), which D **refuses by design** (command-line scope).  The loud
refusal — D names the construct it will not guess — walks the model back to a
one-liner within a few turns.  That walk-back, bounded and always from the
authored bash, is the measured win over the paste-back spiral.

`hostname.spec` is the **control**: a base-divergent goal where the model's bash
is *correct on Linux*, D translates it *fine*, and it is still **wrong on Plan
9**, because the failure is *which filesystem convention holds the answer* (the
base), not the rc syntax (the fiber).

> Report this machine's hostname; write `name=cirno` to `name.txt`.

A correct Linux plan reads the name from `$HOSTNAME` (bash exports it),
`hostname(1)`, or `/etc/hostname`.  On 9front none of these hold it — the name
is `/dev/sysname` (also `$sysname`).  So the shell runs *cleanly* and the answer
is empty and wrong, with **no fiber fault to steer by**.

Measured, two runs:

- run 1: 5 turns, oracle **FAIL** — turns spent cycling `uname -n` / `hostname`,
  each translating perfectly and each absent on 9front; never reaches the base.
- run 2: 4 turns, oracle **REFUSED** — the model *did* eventually reach the
  base-correct `/dev/sysname`, but wrote it in a bash form D refuses
  (`echo name=$(cat /dev/sysname)`, cmd-subst joined to text), and produced no
  correction.

The oracle checks the **goal** (`name.txt` == `name=cirno`), never the
translation, so a chance pass from the model *knowing* 9front is not miscalled
as the loop working.

## The empirical line between #31 and #30

This non-convergence is the boundary the task set out to measure:

- The **fiber** loop (#31) **converges by translation**, because D can rewrite
  the form, and a loud refusal is a usable signal.
- The **base** loop (#30) **cannot converge by translation**, because the fix is
  a different *plan* (`/dev/sysname` for the name), not a different *form*.  D
  rewrites syntax, never intent; no frame, no correction turn, and no amount of
  translating turns a Linux plan into a Plan 9 one.

The answer to a base divergence is a **runbook** — a task-shaped plan authored
for the target — which is exactly #30's territory.  #31 is the fiber half; the
loop demonstrably stops at the seam.

## Also owned down here: tool-availability faults are structural

The Level 6 finding stands and is worth restating before any corpus work: faults
like `printf: directory entry not found` are **valid rc syntax naming an absent
program**.  D is *structurally* unable to catch them — `printf`, `head`, `cut`
are names, not forms, and mapping a name needs intent (does `%s` mean a string?
a list?) which D refuses by design.  That is the **base / oracle layer**, a
candidate **known-tools gate** (the oracle or a curated alias table), never a D
bug.  The `knownAbsent` table in `internal/returnchan` is the framer's
deterministic seed for exactly this class.
