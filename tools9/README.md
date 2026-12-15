# tools9 — host ⇄ 9front development channel

Drive a 9front guest (running under QEMU) from an Arch host: run rc commands,
browse its filesystem, and run the LLM A/B harness — without the serial console
fighting rio for focus.

    make help          # list everything below

## Quick start

    make tools         # build host binaries
    make rev9          # cross-build guest rev9 (into ../fonts for hget)
    make bootstrap     # start host servers + fetch/run rev9 in the guest
    make sh C='ls /'   # one command in the guest, milliseconds

## The channels

QEMU uses **user-mode (slirp)** networking: the guest can reach the host at
`10.0.2.2`, but the host **cannot dial in** to the guest. Two ways around that,
each with a different job:

| channel | direction | use for |
|---|---|---|
| **rev9** | guest dials *out* to host `:27182` | running rc commands (shell) |
| **9P mount** | host dials *in* via a QEMU `hostfwd` | browsing/editing guest files |
| serial | host → `/dev/cons` | bootstrap only (rio steals it, see below) |

### rev9 — command channel (preferred)

`rev9` runs **in the guest**, dials OUT to `rev9host` on the host, and we drive
it from there.  Length-prefixed, binary-safe, no echo, no UART loss.  The host
side speaks to it over a unix socket so any local client can use `rev9ctl`.

    setsid ./rev9host -tcp 0.0.0.0:27182 -sock /tmp/rev9.sock </dev/null >/tmp/rev9host.log 2>&1 &
    # guest (once):  hget http://10.0.2.2:8099/rev9 > rev9; chmod +x rev9; rev9 >[2] /tmp/rev9.err &
    ./rev9ctl 'ls /sys/src'

Set `REV9_LOG=/tmp/rev9io.log` to append every round-trip (command + output) in
a readable form — handy for an Herdr pane that shows all rev9 I/O live.

### 9P mount — filesystem access (plan9port)

The guest's `exportfs(4)` serves its namespace over 9P; the host mounts it with
plan9port's `9pfuse`.  A QEMU `hostfwd_add` opens the host→guest path at runtime
(no reboot).

    make 9p-up                 # export guest / and mount at ~/9front-mnt
    cat ~/9front-mnt/dev/sysname
    make 9p-down

Options: `make 9p-up D=/usr/glenda P=5640 M=~/g U=glenda` (guest dir, port,
mountpoint, exportfs user).  Or call `./9mount.sh` / `./9umount.sh` directly.

**Writes** need (a) a directory the exportfs *user* can write and (b) that user
to be able to traverse to it — `exportfs` runs as whatever user it was started
as (usually `none`).  `n9p` (below) can also write; it takes `N9P_USER=`.

`n9p` is a small self-contained 9P client (no plan9port needed) for scripting:

    ./n9p ls   -l tcp!127.0.0.1!5640 /            # list
    ./n9p cat     tcp!127.0.0.1!5640 /dev/sysname # read
    printf hi | ./n9p write tcp!127.0.0.1!5640 /tmp/f   # write (create/truncate)
    ./n9p mkdir|rm|stat ...

### serial console — bootstrap / fallback

`run-9front.sh` adds `-serial chardev:ser0` (unix socket `/tmp/9front.sock`) and
a QEMU monitor (`/tmp/9front.mon`).  `plan9.ini` needs `console=0 b115200`
(`enable-serial-console.sh`, run with the VM stopped; edits 9fat via qemu-nbd).

    ./serial9d -sock /tmp/9front.sock -in /tmp/serin -out /tmp/serial.log </dev/null &
    ./send9 'ls /'       # paced byte-by-byte; the emulated UART FIFO is 16 B
    cat /tmp/serial.log

**The serial console is not a stable channel once rio is up.**  After rio starts
it takes over `/dev/cons` and rebinds it to the *currently focused window*, so
serial writes and input land in whatever window is on top — output can vanish
into another window or collide with your typing.  Use rev9 (never touches
`/dev/cons`) or the 9P mount for real work; keep serial only for the initial
bootstrap of `rev9`.

Note: 9front's interrupt key over serial is **DEL** (0x7f), not Ctrl-C.

## ⚠️ The inherited-pipe hang (bit us twice)

A **daemonized child that inherits stdout/stderr keeps the caller's pipe open**,
so `cmd | tail` (or an agent tool that captures output) blocks until *that child*
exits — `timeout`, `WaitDelay` and signals will not save you.

Occurrences, both fixed:

1. **rc `run_rc` in the guest** (`orchat.go`, `rev9.go`): a backgrounded
   grandchild (`server &`) held the shell's output pipe, so the tool call hung
   until it died.  Fix: capture to a **temp file**, not a pipe.  Plan 9 has no
   way to invalidate an inherited fd, so the pipe can't be bounded.
2. **`9pfuse` on the host**: it forks into the background but kept our
   stdout/stderr, so `make 9p-up | tail` hung forever.  Fix: launch it with
   `</dev/null >/dev/null 2>&1`.

Rule for every background daemon here: **detach its stdio** (`</dev/null >log 2>&1`
or `setsid`).

## A/B harness

    make ab                         # questions from ab-questions.txt
    ./ab.sh -q 'one question' -n 6  # ad-hoc

For each question it runs the guest's `orchat` twice — `A` with `-noexec` (no
tools) and `B` with tools — then reports answer size and tool counts.  The
result so far: **tools are necessary**; without them the model emits inert
tool-call text and no usable answer.

## Correctness regression test

`make ab` measures size and tool counts; it cannot say whether an answer is
*right*.  `regress/` does: it runs Plan 9 prompt cases, scores every transcript
for **Linux/Bash confusion** (the failure we care about most -- orchat emitting
`2>&1`, `curl`, `head`, `/etc`, ... on rc) and for missed required idioms, and
compares the **aggregate** against a committed baseline.

    make regress                     # run all cases, scoreboard + comparison
    make regress-case C=redirect     # one case, verbose
    make regress-update-baseline     # rewrite the committed baseline
    make regress-selftest            # fixture-test the scorer (no guest)

Needs a booted guest with the `rev9` channel up (`make bootstrap`).  Each
**sample** runs in a fresh `orchat` process (no history).

### Cheap by design

An eval run is bounded by the number of *model calls*, because the guest's
network (SLIRP) processes them one at a time -- parallelism does not help.
So the run is shaped to make few calls, and to make each one cheap:

* **no web_search** (`-nosearch`): a search result is prepended to every later
  prompt, so it inflates every subsequent call.  Dropping it is the single
  biggest cost win, and it isolates how well the model drives Plan 9 from its
  own context instead of from a pasted man page.
* **reasoning off** (`-reasoning off`) and **temperature 0** (`-temp 0`).
* **short turns** (`-rounds 2`): one exploration call, then the answer.

That is ~2s and ~2k tokens per sample -- about 7x cheaper than an unbounded
agentic loop, which is why several samples per case are affordable.

### Samples and the aggregate

orchat has no *usable* sampling seed (OpenRouter ignores `seed` for most
providers), so a single run flaps.  The harness therefore runs each case
`SAMPLES` times (default 2) and adds up two counts over all samples:

* **red** -- Linux/Bash red flags: catalogue patterns in the commands and in
  the answer, plus the case's `must_not_use` / `must_not_use_cmd` hits.
* **miss** -- required idioms the answer omitted (`must_use`).

The comparison is on the totals, with a tolerance (default 3 red flags,
`TOL=n`): the run fails (exit 1) if `miss` rises at all or `red` rises by more
than the tolerance.  Per-case counts are printed so a real shift is visible
under the noise.  `-n`/`-s` override rounds and samples (`make regress -n 3`).

### How it is laid out

    regress/cases/*.case     one file per case
    regress/bashisms.txt     forbidden-pattern catalogue
    regress/score.py         the scorer
    regress/baseline.json    committed aggregate (red/miss)
    regress/selftest.sh      fixtures proving the scorer works

A case file:

    name: redirect
    prompt: On 9front rc(1), how do I send stdout and stderr to one file?
    must_use: >[2=1]              # must appear in the answer
    must_not_use: 2>&1            # must not appear in the answer
    must_not_use_cmd: head        # must not be *run* as a command

Keep cases short and about one command idiom each; they are meant to be
answered in a turn or two.  `score.py` scans the **final answer** (`.out`, with
a negation guard so "there is no `2>&1` in rc" is not a hit) and **every
command the model issued** (`.err`).  `must_not_use_cmd` only fires when the
token *begins a command*, so probing (`whatis pgrep`) is fine, running it is
not.

> **Why `.err`?**  orchat prints the command for each `run_rc` call to
> stderr; `-log` records only `tool run_rc result=N bytes`.  The runner
> therefore captures stdout *and* stderr (`> f >[2] f.err`).  Do not "tidy"
> that away -- the scorer would go blind.

Add a case by dropping a `.case` file in `regress/cases/`; the runner and Make
targets pick it up automatically.

## Serving a local (or fine-tuned) model

The guest reaches the host at `10.0.2.2`, and `orchat` honours `ORCHAT_API_BASE`
(gofun front), so a model served anywhere the tunnel reaches can be scored by the
same `make regress`.  For on-device training see `docs/training-options.md`.

    tools9/train/serve-mlx.sh                  # base MLX model on the Mac
    tools9/train/serve-mlx.sh --adapter ~/...  # a fine-tuned adapter

It starts `mlx_lm.server` on the Mac (ssh host `mac`), opens a tunnel to the
host, and prints the `ORCHAT_API_BASE` for the guest.  Verified end to end: a
guest `orchat` turn answered by a model served on the Mac in ~2s.

## Keeping plan9iso and gofun in sync

`orchat` lives in **saxeum/gofun**; plan9iso does not vendor it.  It pins one
revision in `GOFUN_REV`, `tools9/fetch-gofun.sh` fetches that revision's
`orchat.go` into `fonts/` (served to the guest on `:8099`), and the guest builds
and runs it.

    make gofun              # fetch pinned orchat source into SRVROOT
    make sync-gofun         # pull guest changes into saxeum/gofun, bump the pin
    make check-gofun-sync   # fail if pin / served copy / guest build disagree

### Editing orchat

You edit orchat **in the guest** (`/usr/glenda/soper/gofun`), where the rev9
channel and the tooling live.  The guest has *no push credentials* — it can
`git/pull` from GitHub but not push — so changes come home through the host:

    make sync-gofun

`sync-gofun.sh` exports the guest's new commits with `git/export` over the rev9
channel, `git am`s them onto a host clone of saxeum/gofun (`$GOFUN_HOST_REPO`,
default `~/soper/gofun-repo`), pushes, then rewrites `GOFUN_REV` to the **host**
sha and refreshes `fonts/orchat.go` (the served copy).  `git am` recreates the
commit, so the host sha — not the guest sha — is the pin.  If the clone already
has the guest's tip it just moves the pin.  `--no-push` applies and bumps
locally without pushing.

It prints the line to paste into the plan9iso PR body:

    gofun: saxeum/gofun@<short-sha>

Every plan9iso PR that changes gofun must carry that line, taken from
`GOFUN_REV`, so the eval is reproducible (see issue #4).

### The freshness guard

`make check-gofun-sync` fails if the served copy does not match the pinned
revision, or if the guest is running a different source than the served copy.
A pin that is *revision*-stale but byte-identical is a warning, not a failure —
content is what matters for the eval.
## QEMU / hostfwd reference

The monitor is a unix socket; drive it with `./mon.py`:

    python3 mon.py 'info usernet'
    python3 mon.py 'hostfwd_add net0 tcp::5640-:5640'      # host:5640 -> guest:5640
    python3 mon.py 'hostfwd_remove net0 tcp::5640'
    python3 mon.py 'system_reset'                          # hard reboot

Make a forward permanent by adding `hostfwd=tcp::5640-:5640` to the `-netdev
user,id=net0` line in `run-9front.sh`.

## rc gotchas (bash priors that misfire on Plan 9)

| bash                    | rc                          |
|-------------------------|-----------------------------|
| `cmd 2>&1`              | `cmd >[2=1]`                |
| `cmd 2>/dev/null`       | `cmd >[2]/dev/null`         |
| `head`                  | not in 9front; use `sed Nq` |
| `printf '%s\n' x`       | not in 9front; use `echo x` |
| `strings -n`            | `strings -m`                |
| `$()`                   | `` `{ } ``                  |
| `set -x`                | `flag x +`                  |
| `"double quotes"`       | `"` is literal in rc; use `'single quotes'` |
| `echo rc=$status`       | `=` is a token → parse error; write `echo rc='='$status` |

## Files

    rev9host.go rev9.go rev9ctl.go   reverse command channel
    n9p.go                           9P client (ls/cat/write/mkdir/rm/stat)
    send9.go serial9d.go serial9.go  serial console tools
    9mount.sh 9umount.sh             plan9port 9P mount helpers
    mon.py                           QEMU monitor one-shot

## Regression test

    regress.sh                       runner: cases -> guest -> scorer
    regress/cases/*.case             prompt cases (must_use / must_not_use)
    regress/bashisms.txt             forbidden-pattern catalogue
    regress/score.py                 scorer (answer + commands)
    regress/baseline.json            committed baseline (per-case + total)
    regress/selftest.sh              fixture test for the scorer
    sync-gofun.sh                    round-trip guest orchat changes to saxeum/gofun
    check-gofun-sync.sh              guard the pin / served copy / guest build
    bootstrap.sh                     bring the whole channel up
    ab.sh ab-questions.txt           LLM A/B harness
    run-9front.sh                    launch the VM (serial + monitor + GTK)
    enable-serial-console.sh         add console=0 b115200 to plan9.ini
