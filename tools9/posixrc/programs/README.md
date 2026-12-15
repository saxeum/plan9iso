# programs/ — complex programs driven *through* the translator

Every other corpus in this repo tests the **fiber**: one command line, translated
in isolation.  A single command cannot exercise state — a variable set three
steps ago, a file written then read, a pipeline whose output feeds a decision.

These programs test the **base**: a multi-command, stateful plan.  A
bash-thinking author writes the program; `posixrc` translates each step; the
assembled rc runs on the guest (and on host plan9port rc); the program's own
output proves it worked.  This is translator-in-a-loop as the actual product
(#28).

## The shape of a program

A `.bash` file is a list of POSIX/bash *steps*, one per line, with optional
recovery directives for steps `posixrc` refuses:

```
mkdir -p /tmp/pr01
n=$(grep -c ERROR /tmp/pr01/app.log)
echo "errors=$n" > /tmp/pr01/report.txt
if [ "$n" -gt 0 ]; then echo "ALERT" >> /tmp/pr01/report.txt; fi
### BASH: test "$n" -gt 0 && echo "ALERT" >> /tmp/pr01/report.txt
### RC:   for(f in *.dat) wc -l $f > $f.count
```

- `### BASH:` — the step is refused; **rephrase** it into the translator's
  subset and translate that (the translator stays in the loop).
- `### RC:` — the step is refused and cannot be rephrased; **fall back to native
  rc**.  This is a *bypass* and axis 4 counts it — the honest measure of how
  often the translator was not enough.
- `### DIVERGE: <reason>` — the step translates **perfectly** (the fiber is
  right) but its *plan* meaning differs between bash and rc (the base is wrong).
  Axis 5 counts these.
- `<name>.expect` — lines that must appear in the program's output; the runner
  and the generated session both check them.

## Running

```sh
tests/run_program.sh programs/01_log_report.bash     # one, with transcript
tests/run_programs.sh                                # all, with scorecard
RC=host tests/run_programs.sh                        # run on plan9port rc
tests/gen_session14.sh > tests/sessions/14_translated_programs.rc
tests/run_sessions.sh                                # in the live 9term
```

The guest is the target (`REV9CTL`, default `../rev9ctl`); `RC=host` runs the
same assembled rc under host plan9port rc.  Both pass all five programs.

## The four axes

Each run scores:

1. **ran correctly** — the program's `.expect` lines all appear.
2. **refusals / recovered** — how many steps `posixrc` refused, how many were
   recovered (by rephrase or native rc).
3. **distinct constructs crossed** — which POSIX structures the translator
   carried: pipelines, `&&`/`||`, `$( )` capture, quotes, `VAR=`, globs,
   redirects (in/out/append).
4. **translator bypasses** — how often a step needed native rc.  Lower is
   better; this is the #28 signal for "the translator was the bottleneck".
5. **right-fibers-wrong-base** — steps that translated perfectly yet whose PLAN
   meaning differs between bash and rc: state across a loop seam, `$status`
   empty-on-success, cwd scope.  Declared by `### DIVERGE:`, or auto-counted
   when a program translates every step yet fails its own `.expect` (the
   commands were right and the plan was wrong).  Run with `BOTH=1` to also print
   host-vs-guest divergence for each program.

## Tiers (what breaks, not what repeats)

- **Tier A — state across the seam** (08–10): the finite CEGIS regime is
  supposed to end here.  08 accumulates a counter then reads it much later; 09
  changes directory and resolves a relative path afterwards; 10 chains three
  steps by exit status, one failing on purpose, and *measures* the `$?`/`$status`
  divergence.
- **Tier B — constructs not yet crossed** (11–13): background `&`/`wait`, nested
  command substitution, and `( )`/`{ }` groups (the last is refused on purpose).
- **Tier C — semantics that differ and cannot be fixed** (14): a program that
  *should* be Plan 9 idiomatic, written bash-shape first.  See the note below.

## Reading a red Tier C result

For Tier A/B a FAIL is a regression.  For **Tier C** a refusal or a plan-level
failure is a **success of the test**: it *finds the boundary of the boundary* —
the place where the right command is still the wrong *idea* for Plan 9, and no
translator can repair it.  Do not read Tier C red as something breaking.

The tiers are the boundary-class analysis made executable.  From the note that
motivates them (`deterministic-boundary-class.md`, "Where it does *not*
generalise"):

> It does not reach the base.  Dialect translation fixes *how* a thing is said,
> never *what* to say.  The bash-shaped plan survives translation — every action
> valid rc, the composition nonsense.  The `ps`-shaped plan on a `/proc`-native
> system; the `wait`-shaped plan where the file is `status`.  No amount of
> deterministic boundary fixes that, because a plan is not a lookup.

Tier A probes exactly *where* the deterministic regime is said to end (state
across the seam).  Tier B crosses constructs the subset lacks.  Tier C is the
named example itself — 14 is the plan that reaches for `/proc/self/status` where
9front's file is `/proc/N/status` — written bash-shape first so the boundary can
be measured rather than asserted.

## Why this found what the corpora did not

Driving a *program* on the **real 9front guest rc** exposed a fault the host
oracle had masked: `=` in a word.  `echo a=b` is accepted by plan9port rc but is
`token '=': syntax error` to the guest's stricter rc — so `posixrc` quoted it
(`echo 'a=b'`); see the commit "quote a bare `=` in a word".  A single-command
corpus on the host would never have seen it.

The guest also lacks `printf`, `cut`, `head` — programs stick to tools 9front
actually ships (`echo`, `cat`, `grep`, `sort`, `uniq`, `tee`, `awk`, `sed`,
`sam`, `mk`, `tbl`, `troff`, `cmp`, `wc`).

## Scorecard (guest, 14 programs)

| axis | result |
|------|--------|
| 1 ran correctly | 14 / 14 |
| 2 refusals / recovered | 17 / 17 |
| 3 distinct constructs crossed | 15 |
| 4 translator bypasses | 5 |
| 5 plan-divergences (right fibers, wrong base) | 5 |

Read the numbers per tier, not as a single "better is lower" score:

- **Bypasses (axis 4)** cluster on the programs whose *construct* is outside the
  subset — 05's per-file loop and 13's `( )`/`{ }` grouping.  There the honest
  recovery is native rc; a low bypass count on those would mean the test dodged
  the point.
- **Divergences (axis 5)** cluster on Tier A and C — state across the seam and
  the Linux-shaped plan.  A program can be *fully green* (every command ran) and
  still carry a divergence, which is the whole finding.

A `.guestonly` marker next to a program means the live 9term (host plan9port rc)
must not self-check it: its point is that `/proc` and `/env` differ on 9front.
It still runs in the session, for the record, with a note.
