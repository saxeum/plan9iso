# Level 4 — composition at scale

Levels 1–3 tested the **translator** against programs, one program at a time.
This level tests something the translator alone cannot be blamed for, and the
per-program harness could not see: **composition**.

N units, each *correct alone*, are assembled into one rc script and run as a
batch.  The batch has properties no unit has:

- **shared names** — two units that both bind `n` collide in one rc process,
  where two separate `bash -c` runs would not;
- **shared temp paths** — one unit's output file is another's input by accident;
- **order** — a unit that reads a file may run before the unit that writes it.

## What is new here

Nothing about the *translator*.  Every unit in `units.sh` translates with zero
refusals and zero bypasses.  The new thing is the **oracle**: it is at the
*batch* level, not the command level.

| axis | question | how |
|------|----------|-----|
| 6 batch-equivalent | does the whole assembled rc batch reach the same final state as the same units run as one bash session? | run both, compare the joined assertion files |
| 7 units-correct-in-batch | does each unit's own assertion still hold *inside* the batch? | read each assertion file back from the guest |

## Why axis 6 and axis 7 are separate

`collide.sh` is the demonstration.  Its units are each correct alone; together,
`beta` clobbers the scratch file `gamma` reads.  Result:

    axis6 batch-equivalent      : PASS     (bash and rc agree)
    axis7 units-correct-in-batch: FAIL     (and both are wrong)

Agreement is **not** correctness.  Two shells can agree perfectly and both be
wrong, because the units were only ever tested alone.  That is the property
this level exists to expose — and it is invisible to a per-command oracle.

## Running

```sh
./compose/run_compose.sh compose/units.sh       # the clean case: both axes PASS
./compose/run_compose.sh compose/collide.sh     # axis 7 FAILs, on purpose
./compose/gen_scale.sh 20 > compose/scale20.sh  # a generated N-stage pipeline
./compose/run_compose.sh compose/scale20.sh
```

A units file is valid bash (that is the reference), split by `# @@unit <name>`
lines.  A sibling `<name>.wants` file lists `path|expected-substring` for each
unit's assertion.  `gen_scale.sh` emits a pipeline whose stage *i* reads stage
*i−1*'s output — correct only if every stage runs, in order, with no collision.

Env: `POSIXRC`, `REV9CTL`, `SRVROOT`, `SRVPORT`, `KEEP=1` (keep the work dir).

> Note: a stage must never `cat f >> f` (append a file to itself) — `cat` reads
> its own growth and loops forever, wedging the guest.  `gen_scale.sh` writes a
> fresh `stage$i.txt` per stage for exactly this reason.
