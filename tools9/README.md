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
    bootstrap.sh                     bring the whole channel up
    ab.sh ab-questions.txt           LLM A/B harness
    run-9front.sh                    launch the VM (serial + monitor + GTK)
    enable-serial-console.sh         add console=0 b115200 to plan9.ini
