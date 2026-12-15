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

## Why this found what the corpora did not

Driving a *program* on the **real 9front guest rc** exposed a fault the host
oracle had masked: `=` in a word.  `echo a=b` is accepted by plan9port rc but is
`token '=': syntax error` to the guest's stricter rc — so `posixrc` quoted it
(`echo 'a=b'`); see the commit "quote a bare `=` in a word".  A single-command
corpus on the host would never have seen it.

The guest also lacks `printf`, `cut`, `head` — programs stick to tools 9front
actually ships (`echo`, `cat`, `grep`, `sort`, `uniq`, `tee`, `awk`, `sed`,
`sam`, `mk`, `tbl`, `troff`, `cmp`, `wc`).

## Scorecard (guest, 7 programs)

| axis | result |
|------|--------|
| 1 ran correctly | 7 / 7 |
| 2 refusals / recovered | 7 / 7 (6 rephrase, 1 native-rc bypass) |
| 3 distinct constructs crossed | 14 |
| 4 translator bypasses | 1 |

The one bypass (05_perfile) is a per-file loop each of whose iterations has its
own redirect target — no rephrase expresses that, so native rc is the honest
answer.  The other six refusals were rephrased into the subset, keeping the
translator in the loop.
