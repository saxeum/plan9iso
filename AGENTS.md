# AGENTS.md — working in plan9iso

This repo drives a **9front (Plan 9) guest VM** from this Linux host.  Read
[`tools9/README.md`](tools9/README.md) for the mechanics (channels, rc gotchas,
the inherited-pipe hang).  What follows is how to *work* here.

## The project goal

Make a frontier LLM useful on an **idiomatic 9front/rc system without teaching it
Plan 9**.  The model's native competence is POSIX/bash; Plan 9 is a low-resource
target whose idioms (`/net`, `/proc/N/status`, `$apid`, `>[2=1]`) it knows only
thinly, and where its bash prior actively interferes.  Instead of moving the
weights (#17, closed), we **keep the model in its dense regime and cross into
the target deterministically**, letting an oracle decide correctness.

### The architecture, in three layers

    problem (Plan 9)                      the model never speaks the target
        │
        ▼   the model is a front-end for an arbitrary source language L
      bash  ── dense IR ──  the model is fluent here; it does NOT write rc
        │
        ▼   D  (posixrc)  ── the deterministic boundary: IR -> rc | refuse
      rc    ── the target DSL ──  D is the ONLY writer of rc
        │
        ▼   applied on the guest
     output (rc) ──▶ the how/why is framed back in source coordinates
        │
        ▼   the goal oracle decides: did the task succeed?  (never the model)

- **fiber** — how a command is *written*.  D translates bash→rc and refuses what
  rc cannot express.  Sound by construction; the coverage map is its checkable
  boundary.
- **base** — *which plan* to run.  No translator carries this: a bash-shaped plan
  can translate perfectly and be wrong on Plan 9 (`/proc/self`; `$HOSTNAME` vs
  `/dev/sysname`).  The base is **declared** in runbooks, not synthesised.
- **oracle** — the only adjudicator.  Differential where bash and rc are
  meta-similar; a goal predicate where they are not.  **Translation proposes;
  the oracle decides.**

### The one law

The model is reliable where the data is dense **or** the output is verified, and
plausibly-wrong where neither holds.  We do not fix the weakness; we **shrink
the surface it applies to** — dense-side generation, a verified crossing, and a
curated artifact where the base cannot be inferred.  Hallucination is reduced by
three levers: verifier × rewardable abstention (D's refusal is a *signal*, not an
error) × regime shift (the model writes bash, never rc).  See
`docs/posix-rc/RELATED-WORK.md` for the prior art and what is (not) claimed.

### Finish line

The **kill-switch demo**: a bash-thinking agent, given a task in English, drives
an idiomatic Plan 9 system to a **verified goal** — baseness either covered by a
curated runbook or honestly refused — scored by the oracle on the guest.  That
is #28 (the translator in orchat's loop) unblocked by #30 (the runbook library,
the base layer).

### The work, in order

1. **The base layer (#30)** — the runbook library.  A shared skeleton (task +
   success predicate + oracle kind) with native per-OS bindings; a dispatcher
   `D0` (task→binding, **exit 4**) over the translator `D1` (exit 3).  This is
   the missing half, and it is *proven* missing: the `hostname` control does not
   converge by translation (5 turns FAIL / 4 turns REFUSED).
2. **Close the fiber formally** — the coverage map's exit criterion: every
   `mvdan/sh` node type **mapped-or-refused with a witness**, so "fiber done" is
   falsifiable, not a matter of taste.
3. **The real loop (#28)** — wire #30's dispatch into orchat's loop: select the
   task, `D0` dispatches, bindings run, the oracle decides.  (`author/returnchan`
   is the prototype.)

### The honest limits

- **Verification is the moat, and it is the cost.**  Runbook generation is
  bounded by what you can verify — differential only where the two systems are
  meta-similar, and a *goal* predicate (often manual or VM-only, e.g. a
  destructive `format disk`) where they are not.  Tier-3 runbooks are
  human-authored; that is a real cost, not a detail.
- **Universality is a trap, not a lever.**  Because both systems are general, a
  substrate can *approximate* an effect it cannot express (`bind` → `mount
  --bind`: valid rc, wrong on 9front).  Universality buys plausible corruption;
  the boundary must **refuse**, not approximate.

## The orchestration model

There is one **orchestrator** agent: the phlaude agent on this host, in the
plan9iso checkout.  There are one or more **worker** agents: `orchat` processes
running **inside the 9front guest**.

    host (Linux)                          guest (9front VM)
    ┌───────────────────────┐  rev9       ┌──────────────────────────────┐
    │  orchestrator         │  channel    │  orchat  (worker)            │
    │  (phlaude, this repo) │ ─────────▶  │  orchat  (worker)            │
    │                       │             │  ...                         │
    └───────────────────────┘             └──────────────────────────────┘

The orchestrator **talks to Plan 9 and controls the workers**; it is the only
thing that touches the guest channel.  The workers **do the work on Plan 9**.

### The orchestration rule: push work down to the guest

**Minimise the orchestrator; maximise the workers.**  Any task that is actually
*about Plan 9* — reading or editing guest files, running rc, building orchat,
exploring the system, answering "how do I do X on 9front" — belongs to an
`orchat` worker **in the guest**, not to the orchestrator on the host.

The orchestrator's job shrinks to:

1. deciding what to delegate,
2. keeping the channel healthy,
3. shipping source/config to the guest,
4. reading back results and reporting them faithfully,
5. committing/pushing what the workers produced.

Rule of thumb: **if you (the orchestrator) are about to run a Plan 9 command
yourself, stop and hand it to a worker instead.**  Only do Plan 9 work directly
for channel upkeep (below) or when no worker can be reached.

## The guest channel

`tools9/rev9` is a command channel: the guest dials out to the host, so
`rev9ctl` runs one rc command in the guest and returns its output.

    cd tools9
    export REV9_LOG=/tmp/rev9io.log      # shows the I/O in the pane
    ./rev9ctl 'ls /usr/glenda/soper/gofun'
    make sh C='date'                      # same thing

If `rev9ctl` prints `rev9host: no guest connected`, the guest's `rev9` has died
— see *bringing the channel back up* below.  The serial console (`send9`, and
`/tmp/serial.log`) is the **bootstrap/fallback** channel, not for routine work.

### Running a worker

`orchat` lives in the guest at `/usr/glenda/soper/gofun/orchat` (built from
`orchat.go` in that directory).  Drive one non-interactively by piping a single
message to its stdin:

    ./rev9ctl '. $home/lib/private/env; cd /tmp/work; echo '\''your instruction'\'' | /usr/glenda/soper/gofun/orchat -rounds 12 -noreasoning'

Key points:

- `. $home/lib/private/env` loads `$OPENROUTER_API_KEY` (and the model).  Without
  it orchat exits with `$OPENROUTER_API_KEY is empty`.
- **Always redirect the worker's stdout/stderr to files in the guest** and read
  them back afterwards.  A worker turn can take minutes; a long `rev9ctl` will
  hit the 60 s command timeout, but the worker keeps running — so start it,
  then poll the files:

        ./rev9ctl '. $home/lib/private/env; echo '\''task'\'' | /usr/glenda/soper/gofun/orchat -rounds 12 > /tmp/w/out.txt >[2] /tmp/w/log.txt &'
        # ...later...
        ./rev9ctl 'cat /tmp/w/out.txt; echo ---; cat /tmp/w/log.txt'

- Use `-rounds N` to bound the turn, `-noreasoning` to keep the log readable.
- For many prompts, `tools9/ab.sh` runs workers over a question file.

## Getting code into the guest

The guest's `gofun` repo is wired to `https://github.com/saxeum/gofun` and can
`git/pull` it **directly** (the guest has working TLS).  Prefer that:

    ./rev9ctl 'cd /usr/glenda/soper/gofun; git/pull; go build -o orchat orchat.go'

Source we are iterating on is *also* served to the guest on `:8099` (root
`fonts/`, wired by `make gofun` from the pinned `GOFUN_REV`) for `hget`, and
plan9iso does **not** vendor orchat.  Push a revision to `saxeum/gofun` first,
then pull it in the guest — that keeps one source of truth.

## Bringing the channel back up

Channels die.  Recover in this order:

1. **Test:** `./rev9ctl 'echo alive'`.
2. **Guest `rev9` down** (`no guest connected`): fetch and restart it over the
   **serial** channel.

        ./send9 'hget http://10.0.2.2:8099/rev9 > /tmp/rev9.new; chmod +x /tmp/rev9.new; mv /tmp/rev9.new $home/soper/gofun/rev9; cd $home/soper/gofun; rev9 >>[2] /tmp/rev9.err &'

   (Rebuild the served `rev9` on the host first if `fonts/rev9` is missing or
   stale: `make rev9` in `tools9/`.)  Then re-test with `rev9ctl`.
3. **Serial console dead too** (rio owns `/dev/cons`; `/tmp/serial.log` stops
   growing): the console is wedged — often a stray interactive `orchat` holding
   it.  **Reset the VM** with the QEMU monitor:

        python3 mon.py 'system_reset'

   Watch `/tmp/serial.log` for a clean boot to `term%`, then verify it answers
   (`./send9 'echo OK'`).  A reboot is the reliable fix; do not fight rio for
   the console.

`make bootstrap` starts the host servers (rev9host, the `:8099` HTTP server,
serial9d) and does steps 2 for you when the git/pull path is not needed.

## Conventions

- **Plan 9/rc, not Linux/bash.**  In rc, `2>&1` is `>[2=1]`, `2>/dev/null` is
  `>[2]/dev/null`, `&&` is `;`/`&&`, there is no `head`/`grep -i`/`$()`.  See
  the table in `tools9/README.md`.  (`&&` and `||` *do* work in rc; the common
  mistakes are the redirections above, no `head`/`grep -i`/`$()`, and `=` as a
  bare token.)  Workers get this wrong too — check their commands, and prefer
  the `edit` tool over `sed` for file changes.
- **Detach background daemons' stdio** (`</dev/null >log 2>&1` or `&` with
  redirection).  An inherited pipe hangs the caller — it bit us twice.
- **One worktree per unit of work**, branches named `<type>/<slug>`, per the
  global agent notes.  The plan9iso checkout stays on `master`.
- Record the tested gofun revision as `gofun: saxeum/gofun@<sha>` in any PR
  that depends on it (see issue #4).
