# Level 5 — the oracle itself

Levels 1–4 took the oracle as given and asked whether the **translator** was
right.  This level asks whether the oracle is *worth trusting*.  It applies to
the oracle exactly what a translator needs applied to it: a falsification test.

The method is **mutation testing** (`mutation_test.go`).  Take a bash command
and its *correct* rc translation, then perturb the rc into a plausible
*translator bug* — a dropped append, a swapped redirect, a lost `$()`.  Three
things are then required:

| category | requirement | failure means |
|----------|-------------|---------------|
| **specificity** | the faithful translation, and every equivalent rewrite, shows **no** divergence | the oracle false-alarms → every green result is suspect |
| **sensitivity** | every mutant shows a divergence | the oracle is blind → every green result is suspect the other way |
| **blind spots** | a mutation the oracle *cannot* catch is **named and asserted** | trust is assumed, not calibrated |

The **mutation score** (mutants caught / mutants tried) is the oracle's
sensitivity.  Current: **14/14**.

## What this level found

Running the stricter battery did not just confirm the oracle — it exposed
**three real bugs in the guest oracle** and one *by-design* blind spot.

### 1. Asymmetric file comparison (fixed)

The comparison iterated only over the *bash* side's files:

```go
for name, wf := range want.Files {        // only bash's files!
    if gf, ok := got.Files[name]; ok && gf != wf { ... }
}
```

So a file the rc run **fails to create**, or **creates that bash did not**, was
invisible to the file check (only ever caught by accident, via stdout).  The
verdict logic now lives in `Compare`/`FilesDiverge` (`compare.go`) and is
**symmetric**: every name present on *either* side is checked.
`TestOracleCatchesMissingAndExtraFiles` pins it.

### 2. Doubled / missing trailing newline in seeded files (fixed)

The guest has no `printf` and `echo` always adds a newline.  The old seed writer
split `"a\n"` into `["a",""]` and echoed the trailing `""`, yielding `a\n\n` —
and a body *without* a trailing newline came out *with* one.  The host oracle
writes bodies verbatim, so the two disagreed about the file contents.  Fixed by
splitting off lines and writing the last with `echo -n` when the body has no
trailing newline.

### 3. File bodies glued to the next marker (fixed)

A file with no trailing newline dumped as `appleORACLE-ENDBODY` — `cat`'s last
line ran straight into the marker, and the parser lost the body.  File dumps are
now bracketed by `ORACLE-BODY` / `ORACLE-ENDBODY` on their own lines, and the
parser splits a glued end-marker off the final line.

### 4. Blind spot: stderr and stdout are merged (documented, not a bug)

The oracle captures stdout and stderr **combined** (`oracle.go`), deliberately —
the guest channel delivers one merged stream.  So a *pure* stream swap with no
file to betray it is invisible: `echo ERR >&2` and `echo ERR` both yield `ERR`.
This is the price of an oracle that works over the channel, and
`TestOracleSensitivity/stderr_to_stdout_pure_stream` **asserts** that it is not
caught, so it stays a named limitation rather than a surprise.

## Running

```sh
go test ./internal/oracle/ -run TestOracle -v     # specificity + sensitivity + blind spots
go test ./...                                     # the whole suite
```

The lesson generalises: an oracle that is never tested is an assumption. Mutation
testing converts it into a *measured* instrument — and the three bugs above are
what the measurement bought.
