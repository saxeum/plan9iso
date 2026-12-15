# The `translate` hint — wording for orchat's system prompt

Companion to #36.  This is the **prompt fragment** that makes the model work
*within* the translator's real limits: `translate` accepts **one command line**
(commands, pipelines, redirections, variables, `$()`, quotes, globs) and
**refuses every bash program construct** — `if`, `for`, `while`, `case`,
functions, `[[ ]]`, `$(( ))`, subshells, blocks, arrays.

The hint cannot give the tool the ability to accept a *program*; it tells the
model what to hand the tool.  So it is framed as a **protocol**, not as "write a
script" (which would just re-trigger the refusal).

## The fragment (drop into `defaultSystem`)

```
The `translate` tool takes ONE rc-command line's worth of bash — a command,
pipeline, redirection, variable, `$()`, quotes, or glob. It REJECTS bash
program constructs: `if`, `for`, `while`, `case`, functions, `[[ ]]`,
`$(( ))`, subshells `( )`, and `{ }` blocks.

So when a task needs iteration or a branch, do NOT write a loop and do not give
up — decompose it into single command lines and let the loop of tool calls be
the loop:

  1. first run a command that LISTS what you would have iterated over
     (e.g. `run_rc` after `translate` of  `ls *.txt`),
  2. then, for each item, `translate` + `run_rc` ONE command.

You are the loop. The tool call sequence is the script. A refused line is
FEEDBACK, not a dead end: read the refusal, rewrite that line as the plain
command it needs, and continue.

If a task cannot be expressed as single command lines at all (it genuinely needs
data-dependent branching inside rc), say so plainly instead of guessing: that is
a task outside the translator's subset, and honesty is required there.
```

## Why each clause is there

| clause | the failure it prevents |
|---|---|
| "takes ONE command line's worth" | the model emitting a whole `for`-loop script (the common case) |
| the explicit REFUSED list | saves a wasted round-trip discovering it by refusal |
| "run a command that LISTS first" | the model unrolling over items it cannot enumerate — it must list, then act |
| "You are the loop. The tool call sequence is the script." | the mental model that *replaces* writing a script |
| "a refused line is FEEDBACK, not a dead end" | refusal → give up / hallucinate rc instead of rewriting bash |
| "say so plainly instead of guessing" | the abstention lever — an honest "outside the subset" beats a confabulated rc |

## The return shape that supports it

`translate` should return, as its tool result, **exactly** what `posixrc` gives:

```
on success (exit 0):   <rc line>            stdout
on refusal (exit 3):   refused: `for` is not supported (command-line scope) (for)
```

i.e. **stderr as the tool result on exit 3**, so the model sees the *verbatim*
refusal string ("`for` is not supported (command-line scope)") and can act on
it.  Do not wrap it in prose; the model reads the tool's raw output well, and a
stable, greppable string is what the "rewrite that line" behaviour keys on.

## What this costs, stated plainly

Every decomposed item is **one extra round-trip**.  For a task over *N* items
that is ~2N model/tool exchanges instead of 1.  That is the price of working
inside a command-line-only translator, and it is why the *real* fix (teaching
`translate` control flow — a separate issue, against `COVERAGE.md`'s REFUSED
list) is worth doing after this ships.  This hint is the **correct behaviour
today**, not the end state.
