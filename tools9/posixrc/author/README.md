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
