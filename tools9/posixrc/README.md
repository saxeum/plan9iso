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

## What it translates (v0)

- simple commands, assignments (`VAR=val cmd`), `&&`/`||`/`|`/`&`
- redirections: `>`, `>>`, `<`, `<>`, `&>`, `&>>`, `>|`; fd forms `2>f`→`>[2]f`,
  `2>&1`→`>[2=1]`, `1>&2`→`>[1=2]` (order preserved — rc applies redirs left to
  right, like bash)
- words: single/double quotes (rc has **no** double-quote syntax, so `"..."`→
  `'...'` with `^`-joined expansions), parameter expansion `$x`/`${x}`/`$#x`,
  `$?`→`$status`, `$@`/`$*`→`$*`, command substitution `$( )`→`` `{ } ``
- concatenation: bash adjacency → rc free caret `^`

## What it refuses (by design)

`if`/`for`/`while`/`case`, function definitions, `[[ ]]`, `(( ))`, here-docs and
here-strings, process substitution, brace expansion, parameter operators
(`${x:-...}`), array subscripts, ANSI-C quoting, `!` negation.

## Develop & test

Develop on the **Linux host** against plan9port rc — the same `syn.y` grammar as
the guest — then confirm on the guest.

```sh
go test ./...                              # unit + differential oracle
RC=/usr/lib/plan9/bin/rc go test ./...     # explicit host rc
go build -o posixrc ./cmd/posixrc
```

If no plan9port rc is found the differential test skips (set `RC=path/to/rc`).
