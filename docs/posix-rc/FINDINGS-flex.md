# Flexing the POSIX→rc translator: what the corpus found

For epic **#23**.  A corpus of 160 bash constructs
(`tools9/posixrc/tests/flex.corpus`) run through the translator two ways:

- `tests/flex.sh` — classify every line as **OK** (translated), **REF**
  (refused, fail-loud by design) or **ERR** (a real bug), and with `-v` check
  the translation is *valid rc*.
- `tests/flexdiff.sh` — **differential**: run the line under bash and the
  translation under rc, and compare output and exit status.  A divergence is a
  behavioural bug.

Current state: **translated=130, refused=30, errored=0, invalid-rc=0**, and of
the 130 translated, **127 behave identically** to bash.  The 3 that differ do so
for reasons rc cannot avoid (below).

## Bugs the corpus found (all fixed)

Each of these once produced rc that silently did the wrong thing or died at
runtime.  Regression tests live in `tools9/posixrc/bugs_test.go`.

| # | bash | was emitted | why it broke |
|---|------|-------------|--------------|
| 1 | `echo *` | `echo '*'` | globs single-quoted → pattern killed; should stay bare |
| 2 | `echo *.go` | `echo '*.go'` | ditto |
| 3 | `echo a\ b` | `echo 'a\ b'` | POSIX `\ ` is a literal space; rc kept the backslash → printed `a\ b` |
| 4 | `echo \*` | `echo *` | escaped star lost its escape → became a pattern |
| 5 | `echo $#` | `echo $#` | bash `$#` is the **arg count**; rc `$#` is a syntax error.  rc spells that with `$#*` |
| 6 | `echo $$` | `echo $$` | bash shell PID; rc `$$` is a syntax error.  rc uses `$pid` |
| 7 | `echo $!` | `echo $!` | bash last-bg PID; rc has no `$!`.  rc uses `$apid` |
| 8 | `echo ${x}.c` | `echo $x^.c` | rc joins with `^`; if `$x` is **unset** rc dies *"null list in concatenation"*.  Null-safe form is `$"x^...` |
| 9 | `echo pre${x}post` | `echo pre^$x^post` | ditto |
| 10 | `echo "x=${y}.c"` | `echo 'x='^$y^.c` | same null-list trap inside a double-quoted word |
| 11 | `echo ~` | `echo ~` | bash expands `~` to `$HOME`; rc has **no** tilde.  rc idiom is `$home` |
| 12 | `echo ~/sub` | `echo ~/sub` | ditto → `$home/sub` |
| 13 | `echo "tab\there"` | `echo tabthere` | inside bash `""` a backslash before a non-special char is **literal**; the translator was eating it |

Bugs 1–4 are one root cause (`rcQuoteLit` didn't know that glob bytes are
rc-special, and nothing interpreted POSIX backslash escapes).  Bugs 5–7 are the
special-parameter table.  Bugs 8–10 are rc's list-vs-string model: `$x` is a
*list*, and `^` against an empty list is a hard error, where bash yields `""`.
Bugs 11–12 are the tilde / `$home` mismatch.

## The three irreducible divergences

These are **not** bugs — no rc translation can mimic bash, because the thing
being read has a different shape:

- `echo $$` — both print a PID, but rc prints *rc's* PID.  Bash would print its
  own.  Same form, different value by construction.
- `echo $?` — bash `$?` is a numeric exit code; rc's `$status` is the **wait
  message string**, *empty* on success.  `$status` is the closest thing rc has.
- `echo $0` — bash `$0` is the script name; rc's `$0` is the fixed path
  `/usr/lib/plan9/rcmain`.  rc has no argv[0]-name.

Everything else in the corpus either translates and matches bash, or is
**refused on purpose** (30 cases): control flow (`if`/`for`/`while`/`case`),
subshells and brace blocks, here-docs, `$(( ))`, `${x:-...}` and the other
parameter operators, `[[ ]]`, process substitution.  Refusal is a deliberate
fail-loud, exit 3 — the agent gets a clear "outside the subset" rather than a
guess.

## The rc model the fixes encode

Worth stating once, because it drives every one of the fixes:

- **Globs live in a word's *unquoted* parts.**  rc globs `* ? [ ... ]` exactly
  where bash does; a `*` inside quotes is literal in both.  So the translator
  must keep *unescaped* glob bytes bare and quote everything else.
- **rc has backslash in no quotable position, except as a literal character.**
  POSIX `\c` means literal `c`; rc leaves a backslash as itself.  So POSIX
  escapes must be interpreted on the bash side before emitting.
- **`$x` is a list; `$"x` is a single string** (rc(1), "Arguments and
  Variables").  A list joined with `^` must be non-empty; `$"x` is the empty
  string when unset.  Any `^`-join of a parameter uses `$"`.
- **Tilde is not rc.**  `~` is an ordinary character; `$home` is the idiom.

## Reproducing

```sh
cd tools9/posixrc
go test ./...              # includes bugs_test.go regressions
./tests/flex.sh            # classify the corpus
./tests/flexdiff.sh -v     # differential bash-vs-rc, per case
```

Add a case to `tests/flex.corpus` and both harnesses pick it up.
