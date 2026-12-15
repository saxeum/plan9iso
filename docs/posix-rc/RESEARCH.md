# POSIX→rc translation — background, prior art, and scope

Research notes for epic **#23** (deterministic POSIX→rc translation), gathered
before any code.  Written to fix the *scope* first: this is an agent that must
**manipulate an idiomatic Plan 9 system**, so the target is idiomatic `rc`
*commands*, not a POSIX runtime on Plan 9.

## The goal, stated precisely

An agent that drives a real 9front system.  The agent's native competence is
POSIX; the system speaks `rc`.  Rather than ask the model to *be* Plan 9 (which
it fails — see `docs/sft-eval/results.md` and `docs/training-options.md`), we
interpose a **deterministic translator**: the agent thinks in POSIX, emits a
bash command, the translator emits `rc` (or refuses), the guest runs it.

This is the opposite tack to the training work (#17, closed): instead of moving
the weights, exploit the prior as *input* to a tool that can be verified.

**Out of scope: APE.**  Plan 9 ships the ANSI/POSIX Environment (`/bin/ape`,
incl. `ape/sh`), and it is a **no** here.  APE drags a whole POSIX personality
into the namespace; it is the wrong tool for an agent that must operate an
*idiomatic* Plan 9 system, and it is not what we are translating to.  The target
is `rc`.

## Why a translator is tractable (and not a research project)

1. **rc is a small language with a local, normative grammar.**  The 9front
   source in this repo carries the real yacc grammar:
   `mnt/sys/src/cmd/rc/syn.y` — **~90 lines**.  The target is fully specified,
   not "whatever bash does."

2. **rc is normative here too.**  `mnt/sys/man/1/rc` is the authority for the
   semantics that matter (redirections, free carets, list variables).

3. **There is a real oracle.**  Run the bash side and the rc side and compare
   the *semantic result* (exit status, normalized output, side effects).  A
   translator can be proved correct on a corpus, mechanically, forever — the one
   property every earlier idea in this thread lacked.

## Prior art

### Transliteration tables (vocabulary, not tools)

Both are *prose tables for humans*; neither is a program.  No bash→rc
transpiler was found — the space is empty.

- **`unix2plan9`** — 9front wiki (`http://wiki.a-b.xyz/unix2plan9.html`,
  mirrored at `wiki.9front.org`).  Command table, **shell-constructs** table
  (`sh`→`rc or ape/psh`, `$@`→`$*`, `.profile`→`$home/lib/profile`,
  `~`→`$home`, `source .`→`.`, `PATH=$PATH:...`→`bind -a dir /bin`), GUI and
  file tables.  This is the mapping-table seed for #25.
- **Plan 9 wiki "Unix to Plan 9 command translation"**
  (`https://9p.io/wiki/plan9/Unix_to_Plan_9_command_translation/`).  Older,
  official-ish.  Command classes + tool table: `head`→`sed 11q`, `make`→`mk`,
  `which`→`whatis`, `id`→`echo $user`, `ping`→`ip/ping`, etc.

### Parsing infrastructure

- **`mvdan.cc/sh/v3`** (Go) — a POSIX/bash/zsh **parser + interpreter**,
  actively maintained.  **This is the front-end.**  It yields a real POSIX AST,
  so the translator maps *syntax*, not regex-matched text.  Go also matches the
  repo's existing host tools and cross-builds cleanly for the guest.
- **Morbig** (OCaml) — a static parser for "a well-defined and realistic subset
  of the POSIX shell."  The *tool* is less useful than the *idea*: it shows how
  to draw a translatable POSIX subset, which is issue #24's deliverable.

### Oracle / semantics prior art

- **Smoosh** — "Executable formal semantics for the POSIX shell"
  (arXiv 1907.05308).  A formal model of what the bash side *means*, so the
  differential harness (#26) has a specification rather than "run bash and
  hope."
- Standard practice: differential execution across shells (dash vs bash vs
  `bash --posix`) — the same technique, applied to two *shell languages*
  instead of two shells.

## The host/guest toolchain (verified)

The whole development loop runs on the **Linux host** against **plan9port**,
then confirms on the guest.

| Need | Present | Evidence |
|---|---|---|
| Go | `go1.27.4` | `go version` |
| plan9port | `local/plan9port 20261127-1` | pacman |
| host `rc` | `/usr/lib/plan9/bin/rc` | runs `rc -c '...'` |
| plan9port rc **source/grammar** | `/usr/lib/plan9/src/cmd/rc/syn.y` | same file as the guest's |
| guest `rc` | `/bin/rc` | via `tools9/rev9ctl` |

**Parity test** (host plan9port rc, run from this host):

```
echo a b c > file                 # works
ls /nonexistent >[2]/dev/null     # redirects; $status=1; script continues
x=abc; echo $x^.def               # free caret -> abc.def
args=(1 2 3); echo $args(2)       # list vars -> 2;  $#path -> 27
ls /nope >/dev/null >[2=1]        # left-to-right redir; status=1
```

All behave as `rc(1)`/`syn.y` specify.  **A passing host run is strong
evidence; the guest run is the confirmation.**

Consequence for #26: the differential oracle should run the **bulk of cases on
the host** (fast, instant, CI-able — no VM round-trip) and reserve the **guest**
for a confirmation pass.  Two oracles: fast (host plan9port) and authoritative
(guest).

## The rc surface we must target (from `syn.y` and `rc(1)`)

Tokens / constructors (`syn.y`):
`FOR IN WHILE IF NOT TWIDDLE BANG SUBSHELL SWITCH FN WORD REDIR DUP PIPE SUB
SIMPLE ARGLIST WORDS BRACE PAREN PCMD PIPEFD`.

The semantic deltas that make a faithful translator non-trivial:

- **Redirection by fd, in brackets, left to right.**  `>file`, `>>file`,
  `<file`, `<<eof`, `<>file` (open once, read+write); `>[2]f`; dup `>[2=1]`,
  `<>[3=fd]`, `>[2=]` (close); `|[fd]`, `|[fd0=fd1]`.  **Order matters** —
  `rc(1)` gives the `>/dev/null >[2=1]` vs `>[2=1] >/dev/null` example.  Bash's
  `2>&1` must map to `>[2=1]` **and** be placed correctly relative to other
  redirs.
- **Free carets.**  rc inserts `^` between adjacent unquoted words; `cc -$flags
  $stem.c` == `cc -^$flags $stem^.c`.  A translator emitting `$var.suffix` must
  emit `$var^.suffix`.
- **Variables are lists.**  `$*`, `$#var`, subscripts `$var(n)` (origin 1),
  ranges `$var(m-n)`, `$var(m-)`.  bash `$@`→`$*`; `${var}`→`$var`; array
  access differs.
- **Assignment / environment.**  bare `name=value` at command start (not `$`);
  `/env` vs exported env; `= ` as the assignment operator (`syn.y`:
  `assign: first '=' word`).
- **Control flow keywords:** `if`/`if not`, `for(...)`, `while`, `switch`,
  `fn`, `~` (pattern match), `` `{...} `` (backquote, not `$(...)`),
  `@ {...}` (subshell), `$ {...}` (SUB).

## Scope decision (feeds #24)

The one question that must be answered before code — **what is being
translated:**

- **Idiomatic-rc commands (chosen).**  The unit is a *command line* the agent
  will run.  Small surface, high value, directly scorable by `make regress`
  (#28).  This is the scope.
- ~~Transitive-POSIX scripts~~ — off the table with APE; not the goal.

Within that scope, the guiding rule stands (from epic #23): **fail loud, never
silent.**  Translate a *defined subset*, and **refuse** anything outside it.
"No clean rc equivalent" is a feature; silent mistranslation is the disease we
are designing against.

## Open questions carried into the issues

- **#24:** pin the translatable subset (from `syn.y` + the tables above) and the
  refusal boundary; state what "equivalent" means for #26.
- **#25:** front-end `mvdan/sh` AST → rc emitter; mapping table seeded from
  `unix2plan9` and `rc(1)`; refusals as first-class (exit code / JSON).
- **#26:** differential oracle; **host plan9port rc = fast oracle**, guest =
  confirmation; Smoosh's semantics as the model of the bash side.
- **#27:** model bootstraps idioms/mappings/adversarial cases — accepted only if
  the oracle passes them.
- **#28:** translator in orchat's command loop; measured by `make regress`.

## References

- `mnt/sys/src/cmd/rc/syn.y` — rc grammar (local, normative).
- `mnt/sys/man/1/rc` — rc semantics: redirections, free carets, variables.
- `unix2plan9` — 9front wiki, `http://wiki.a-b.xyz/unix2plan9.html`.
- Plan 9 wiki, "Unix to Plan 9 command translation", `https://9p.io/wiki/plan9/`.
- `mvdan.cc/sh/v3` — Go shell parser/interpreter, `https://github.com/mvdan/sh`.
- Morbig — static POSIX-shell parser, `https://github.com/colis-anr/morbig`.
- Smoosh — executable formal semantics for the POSIX shell, arXiv:1907.05308.
