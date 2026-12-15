# posixrc — a POSIX→rc command translator

A deterministic translator from a defined subset of POSIX/bash **command lines**
to idiomatic Plan 9 [rc(1)](http://man.cat-v.org/9front/1/rc).  Part of epic #23;
background and scope in [`../../docs/posix-rc/RESEARCH.md`](../../docs/posix-rc/RESEARCH.md).

The purpose: an agent whose native competence is POSIX can think in bash and
drive an *idiomatic* Plan 9 system, with this tool as the verifiable boundary
layer — instead of asking the model to *be* Plan 9 (which fails).  APE is
explicitly out of scope.

## Usage

```sh
posixrc 'ls -l 2>&1 | grep foo > out.txt'
# => ls >[2=1] | grep foo >out.txt

echo 'cd /src && mk' | posixrc
```

Exit codes: `0` ok · `1` usage · `2` parse error · `3` **refusal** (outside the
translatable subset — a feature, not a failure).

## Design

- **Front-end:** [`mvdan.cc/sh/v3`](https://github.com/mvdan/sh) parses bash to a
  POSIX AST.  The translator maps *syntax*, never text.
- **Fail loud.**  Everything outside the subset is refused
  (`*posixrc.Refusal`), never guessed.  Silently-wrong translation is the
  failure mode this tool exists to avoid.
- **Normative target:** `mnt/sys/src/cmd/rc/syn.y` (grammar) and
  `mnt/sys/man/1/rc` (semantics).
- **Oracle:** `internal/oracle` runs the bash input and the translated rc and
  compares exit status, normalized stdout, and touched files.  A mapping is
  correct only if the differential test passes.

## Deployment & end-to-end (#28)

`posixrc` cross-builds for **plan9/amd64** and runs *on the guest* — the Go
runtime and `mvdan/sh` parser both work on 9front.  This is what makes it
usable as orchat's command boundary: orchat execs
`envOr("ORCHAT_RC", "rc") -c cmd`, so a wrapper that pipes `cmd` through
`posixrc` and into `rc` needs **no orchat source change**.

`cmd/rctranslate` is that wrapper: a drop-in for orchat's `ORCHAT_RC`.  It
translates the command, then runs the result with the real `rc`:

```
ORCHAT_RC=/tmp/rctranslate orchat ...      # every run_rc goes through rc
rctranslate -c 'ls -l 2>&1'                # translate, then exec rc
rctranslate -translate-only -c '...'       # print the rc, don't run
rctranslate -show -c '...'                 # show the rc, still run it
```

Out-of-subset input is **refused**: nothing runs, the reason goes to stderr,
and the exit code is 3 (or `-fallback` runs the original opt-in).

`make integration` (`./integration.sh`) is the honest #28 test.  The regress
scorer reads the model's *emitted* command, so a silent translator improves
behaviour without moving that score; what is measurable and matters is the
before/after: the same POSIX command under plain rc vs through `rctranslate`.
`ls /nope 2>/dev/null` under plain rc on 9front prints
`ls: 2: directory entry not found: '2'` (silent corruption); through the
wrapper it becomes `ls /nope >[2]/dev/null` and behaves.

`make e2e` (`./e2e.sh`) proves the deployed path end to end: it cross-builds the
real binary, ships it to the guest through the same `:8099` server the guest
uses for orchat, runs it there, and checks the guest binary's translations
against the host binary's — 10/10 cases.  It skips cleanly if the guest channel
or the `:8099` server is down.

## What it translates (v0)

- simple commands, assignments (`VAR=val cmd`), `&&`/`||`/`|`/`&`
- redirections: `>`, `>>`, `<`, `<>`, `&>`, `&>>`, `>|`; fd forms `2>f`→`>[2]f`,
  `2>&1`→`>[2=1]`, `1>&2`→`>[1=2]` (order preserved — rc applies redirs left to
  right, like bash)
- words: single/double quotes (rc has **no** double-quote syntax, so `"..."`→
  `'...'` with `^`-joined expansions), parameter expansion `$x`/`${x}`/`$#x`,
  `$?`→`$status`, `$@`/`$*`→`$*`, command substitution `$( )`→`` `{ } ``
- globs: `*`/`?`/`[class]` stay patterns; **class negation is rewritten** from
  bash's `[!a]`/`[^a]` to rc's `[~a]` (rc would otherwise match a literal `!`
  or `a` — the wrong set)
- empty strings: an empty `""` becomes `''` (rc would otherwise emit a bare
  `^`, a syntax error, when joined to a neighbour)
- `unset NAME` → `NAME=()` (rc has no `unset` builtin; `()` empties the var)
- `:` → `true` (bash's no-op builtin; rc has none)
- quoted parameters: inside `"..."` bash makes every expansion one string, so
  `$x` → `$"x` (rc's bare `$x` is a *list* that vanishes when empty); `"$*"`
  → `$"*` (one string), but `"$@"` → `$*` (stays a list)
- `$@`/`$*` joined to text (`x$@y`) → `x^$"*^y` (same one-string rule; a bare
  `$*` would distribute or die "null list in concatenation")
- concatenation: bash adjacency → rc free caret `^`
- a trailing `\` is quoted: rc reads a bare backslash as its escape and, at
  end of line, as line-continuation (so `echo \` would swallow the newline)

## What it refuses (by design)

`if`/`for`/`while`/`case`, function definitions, `[[ ]]`, `(( ))`, here-docs and
here-strings, process substitution, brace expansion, parameter operators
(`${x:-...}`), array subscripts, ANSI-C quoting, `!` negation, and

- **`~user`** home lookup (rc can only expand `~`, via `$home`);
- **`$(cmd)` joined to text or inside `"..."`.**  rc expands a substitution
  as a *list*; bash is one string.  `a$(echo b c)d` would give `abd acd` where
  bash gives `ab cd`, and `"$(ls)"` would split where bash keeps newlines —
  rc cannot express either, so both are refused.  A plain, unquoted, whole-word
  `$(cmd)` → `` `{cmd} `` is fine.
- **`read v`** — bash reads a stdin line into `$v`; Plan 9's `read` is a
  different program (it prints file heads), so the same spelling runs the wrong
  thing.
- **`X=new cmd $X`** — a prefix assignment whose name is *also read* in the
  same command.  bash expands the arguments first (old `$X`), rc assigns first
  (new `$X`); split into two statements.
- **array literals, `a=(x y)`** — rc has no list-literal assignment; ignoring
  the `Assign.Array` field used to emit `a=''` and silently drop the elements.

The *complete, checkable* list is [`COVERAGE.md`](COVERAGE.md): every
`mvdan.cc/sh` syntax node type classified **mapped / refused / not-applicable**
with a witness, enforced by `internal/coverage/coverage_test.go`.  Regenerate
with `go run ./cmd/coverage-gen`.  When that test passes, "the translator is
done" is a finite claim — unlike a corpus, which never terminates.

## Regression corpora

- `tests/flex.corpus` — the original surface (~170 lines).
- `tests/flex2.corpus` — a second, nastier corpus added while hunting the
  `[!a]`/`unset`/`""`/brace faults: escapes, special parameters, empty
  strings, glob classes, tilde forms, joined substitutions.

```sh
./tests/regress.sh           # mode 1: unit tests + both corpora
./tests/run_sessions.sh      # mode 2: live 9term sessions (needs :5 up)
```

## Develop & test

Develop on the **Linux host** against plan9port rc — the same `syn.y` grammar as
the guest — then confirm on the guest.

```sh
make test          # unit tests + host differential oracle (fast)
make test-diff     # the host differential oracle, verbose
make test-guest    # the authoritative oracle: bash (host) vs rc (9front guest)
make build         # -> ./posixrc (host)
make build-guest   # -> ./posixrc.plan9 (9front/amd64)
make e2e           # deploy to the guest via :8099 and compare
make integration   # the #28 test: the rctranslate ORCHAT_RC boundary
```

Two oracles (#26):

- **Host (fast):** bash vs `plan9port` rc (`/usr/lib/plan9/bin/rc`) — same
  `syn.y` grammar as the guest.  Skips cleanly if no rc is found (set `RC=`).
- **Guest (authoritative):** bash on the host vs rc on the 9front guest, via
  `tools9/rev9ctl`.  Needs the channel up and `rev9ctl` built; skips cleanly
  otherwise.  `internal/oracle/guest.go` drives it.

Both compare exit *success/failure* (rc's `$status` is a string, null on
success — rc(1)), combined output, and touched files.

Notable rc facts the oracle pinned down (each caught a real bug or would have):

- rc has **no double-quote syntax**; `"..."` is literal.  bash `"..."` → rc
  `'...'` with `^`-joined expansions.
- `#` starts a comment in rc (so marker lines must not begin with it).
- an **empty block `{}`** is a syntax error.
- `$status` is empty on success, a wait message on failure — not a number.
- a rewritten negated glob echoes with `~`: when `[!a]` matches *nothing*, bash
  prints the pattern as typed (`[!a]`) and rc prints the rewritten form
  (`[~a]`).  Inherent to the rewrite; the *matched* set is identical.
- a **pipeline's `$status` is a list** of every component's, not just the last
  command's: `a | b` leaves `$status` = (`$a`'s status `$b`'s status), so
  `false | true` is *non*-null in rc though bash's `$?` is 0.  Inherent to rc;
  the translation of `a | b` is faithful, only the observed status differs, so
  the oracle reports it as a known divergence rather than the translator.
- a command for the guest must be **one line** (the channel carries one line).
