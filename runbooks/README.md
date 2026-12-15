# runbooks/ — the BASE layer (#30)

The translator (#25) compiles the **fiber**: *how a command is written*.
It structurally cannot hold the **base**: *which plan to run*.  A bash-shaped
plan can translate perfectly and still be wrong on Plan 9 — a plan that reaches
for `/proc/self/status` finds nothing (9front has no `/proc/self`), and `echo a=b`
(a `=` in a word) is accepted by host plan9port rc and rejected by the guest's
stricter rc.  No amount of translation fixes a wrong plan.  **The base must be
declared, not synthesised.**  That declaration is a runbook.

## What a runbook is

A task, expressed once, with native per-OS bindings:

    runbooks/<task>/
      skeleton.md     task identity + params + the SUCCESS PREDICATE + oracle kind
      linux.sh        native Linux binding
      plan9.sh        native Plan 9 binding
      cases/          one file per counterexample (the CEGIS loop)

The skeleton is **shared**; only the *imperatives* differ.  There is **no
source/target** here (unlike the translator): both bindings are first-class and
native.

## The four rules (each runbook must satisfy them)

1. **One skeleton, N bindings.**  The task and its success predicate are written
   once; drift between bindings is the bug the skeleton prevents.
2. **Native, not translated.**  A Plan 9 binding is written in Plan 9 idioms.
   The translator may be used *inside* a binding for the meta-similar parts
   (fiber), but the binding's shape is the OS's.
3. **A declared oracle.**  Each skeleton states one:
   - `goal` — run the binding, check the success predicate (the default; the
     only option when the two OSes have different object models);
   - `differential` — the Linux binding is the reference for the Plan 9 one
     (only for meta-similar tasks).
4. **A refusal is honest.**  If a task cannot be verified cheaply or safely, the
   runbook says so and is **not** auto-generated.  Verification is the moat:
   generation is only as general as verification.  `store_filesystem` is the
   honest example (destructive, VM-only oracle).

## The D0 / D1 split

The runbook splits the deterministic boundary into two stages:

    D0 : (task, params) -> binding | refusal(4)   dispatch: sound by COVERAGE
    D1 : binding-commands -> rc    | refusal(3)   translate: sound by CONSTRUCTION

- **exit 4** = no runbook for this task — **new**, and distinct from **exit 3**
  = no translation for this construct.  Two holes, two levels.
- **The fallbacks differ, and that is the point.**  exit 3 sends the model back
  to another *translation* (the base stays safe).  exit 4 sends it to
  *proposing a plan* — the uncurated, base-unsafe path.  **Runbook coverage
  delimits where the base is trustworthy** (`runbook frontier` reports the rest).

D0 *dispatches*: it selects the binding and the binding **executes**.  It is
never "read the runbook as text and decide to follow it" — that is RAG, and it
gets overridden (see #30).

## The series (ordered by increasing base-divergence)

| task | tier | oracle | base divergence |
|---|---|---|---|
| `rename_identifier` | 1 | differential | 9front `sed` has no `-i` (edit via temp+`mv`) |
| `pipeline_report` | 1 | differential | 9front ships no `cut`/`head` (use `awk`) |
| `build_artifact` | 1 | goal | `go build` on both; the *orchestration* differs |
| `process_observe` | 2 | goal | `/proc/N/stat` (Linux) vs `/proc/N/status` (Plan 9) |
| `service_listen` | 2 | goal | `ss` (Linux) vs `/net/tcp/N/status` (Plan 9) |
| `store_filesystem` | 3 | goal | `mkfs.ext4`+`mount` vs `prep`+`fossil` — a storage *ontology*; **destructive, human-authored** |
| `serve_page` | 3 | goal | no `python -m http.server`; an `rc` listener over `/net/tcp` |

The series is a **demonstration, not a library**: the point is that the *shape*
scales, not that the list is complete.

## Using it

    # D0 dispatch (exit 0 = binding selected; exit 4 = no runbook)
    runbook dispatch process_observe plan9

    # structural check: every runbook has a skeleton, both bindings, >=1 case,
    # and the series carries a tier-3 runbook
    runbook check

    # the coverage axis: tasks with no runbook (the base-unsafe frontier)
    runbook frontier task_a task_b

    # run a binding on the target and apply its declared oracle
    author/runbook.sh process_observe plan9

## The honest limits

- **Verification is the moat, and it is the cost.**  `differential` only where
  the two systems are meta-similar; a `goal` predicate is often VM-only or
  manual (e.g. a destructive format), and is then human-authored.
- **Universality is a trap, not a lever.**  Because both systems are general, a
  substrate can *approximate* an effect it cannot express (`bind` →
  `mount --bind`: valid rc, wrong on 9front).  Universality buys plausible
  corruption; the boundary must **refuse**, not approximate.  `rename_identifier`
  is written as a *literal* rename for exactly this reason — a word-boundary
  `\b` pattern silently no-ops on 9front's `sed`, so the task is "literal
  token", and the word-boundary trap is recorded as a case.

## Verification status (what is actually checked)

D0 and the library structure are unit-tested (`make test-runbook`, `make
runbook`).  The native bindings were run on the 9front guest -- the
authoritative oracle, not the host -- and the failures became `cases/`:

| task | guest verdict |
|---|---|
| `rename_identifier` | WORKS (literal rename, byte-identical) |
| `pipeline_report` | WORKS (`uniq -c` counts first; `awk -v c'='$col`) |
| `build_artifact` | `go` present; `&&` works |
| `process_observe` | WORKS (state is `/proc/N/status` field 3 = `Sleep`) |
| `service_listen` | WORKS (listener found via `/net/tcp/*/local`) |
| `serve_page` | WORKS (`ip/httpd` from `/usr/web`; fetch via guest IPv4) |
| `store_filesystem` | **cannot run here**: `prep`/`fossil` absent (destructive, human-authored) |

Guest facts that a binding must respect (each is a `cases/` file): `#!/bin/rc`
not `#!/usr/bin/env rc`; an unquoted `=` inside a word is an rc syntax error;
`/proc/N/status` is one line, state at field 3; no `$()` in rc, no loopback
interface on this guest, `path` is the command search path, `ip/httpd`'s
webroot must be inside its namespace, and `dirname`/`printf`/`cut`/`head` are
absent.

## Tested revision

`gofun: saxeum/gofun@1269d47ed299268fb59367c1ab1e9409808326ad` (see #4).
