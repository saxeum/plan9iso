# POSIX->rc translator: node coverage

The soundness boundary of the translator, stated as a map over
`mvdan.cc/sh/v3@v3.15.0` syntax node types.

Every node type the parser can produce is classified **mapped**,
**refused**, or **not-applicable**, with a witnessing input for the
first two.  `coverage_test.go` walks this table and fails if a node
type is unclassified, if a table entry is stale, or if a witness does
not do what its class says.  When it passes, "the translator is done"
is a finite claim -- unlike a fuzz corpus, which never terminates.

Discovered node types: **46**.  Classified: **46**.

## Mapped (10)

| node | witness | note |
|------|---------|------|
| `*syntax.Assign` | `x=1 ls` | VAR=val, both bare and prefix |
| `*syntax.BinaryCmd` | `a && b \| c` | &&, ||, | (rc spells them the same) |
| `*syntax.CallExpr` | `ls -l /tmp` | the common case: a simple command |
| `*syntax.CmdSubst` | `echo $(pwd)` | $() and backticks -> `{ } |
| `*syntax.DblQuoted` | `echo "a $x"` | double quotes -> rc single quotes with ^ joins |
| `*syntax.Lit` | `echo hello` | a literal word |
| `*syntax.ParamExp` | `echo $x ${y} $#z $?` | the common forms ($x, ${x}, $#x, $?) map; exotic operators are refused by paramC |
| `*syntax.Redirect` | `ls >o 2>&1 <i` | fd-numbered redirs -> >[2=1] etc. |
| `*syntax.SglQuoted` | `echo 'a b'` | single quotes; rc's only literal quotes |
| `*syntax.Stmt` | `ls` | a statement; `&` maps, `!` negation is refused at the Stmt level |

## Refused (27)

| node | witness | refusal |
|------|---------|---------|
| `*syntax.ArithmCmd` | `((1+2))` | (( )) arithmetic command |
| `*syntax.ArithmExp` | `echo $((1+2))` | arithmetic expansion; no rc equivalent |
| `*syntax.ArrayElem` | `a=(x y)` | array element; the array literal is refused as a unit |
| `*syntax.ArrayExpr` | `a=(x y)` | array literal; refused (arrays have no rc list-literal equivalent) |
| `*syntax.BinaryArithm` | `$((1+2))` | reachable only under a refused arithmetic parent |
| `*syntax.BinaryTest` | `[[ a && b ]]` | reachable only under a refused [[ ]] |
| `*syntax.Block` | `{ ls; }` | brace block; rc has no bare group in command-line scope |
| `*syntax.CStyleLoop` | `for ((i=0;i<3;i++)); do b; done` | reachable only under a refused for-loop |
| `*syntax.CaseClause` | `case x in a) b;; esac` | rc uses switch |
| `*syntax.CaseItem` | `case x in a) b;; esac` | reachable only under a refused case |
| `*syntax.CoprocClause` | `coproc ls` | coproc; no rc equivalent |
| `*syntax.DeclClause` | `declare x=1` | declare/local/export; no rc equivalent |
| `*syntax.ExtGlob` | `echo @(a\|b)` | extended globbing |
| `*syntax.ForClause` | `for i in a; do b; done` | for; needs multi-statement scope |
| `*syntax.FuncDecl` | `f() { ls; }` | function defs; out of command-line scope |
| `*syntax.IfClause` | `if a; then b; fi` | if; needs multi-statement scope |
| `*syntax.LetClause` | `let x=1` | let; no rc equivalent |
| `*syntax.ParenArithm` | `$(((1+2)))` | reachable only under a refused arithmetic parent |
| `*syntax.ParenTest` | `[[ ( a ) ]]` | reachable only under a refused [[ ]] |
| `*syntax.ProcSubst` | `cat <(ls)` | process substitution |
| `*syntax.Subshell` | `(ls)` | rc subshell is `@ { ... }`; refused for now |
| `*syntax.TestClause` | `[[ -f x ]]` | [[ ]]; rc uses ~ and test |
| `*syntax.TimeClause` | `time ls` | time; no rc equivalent |
| `*syntax.UnaryArithm` | `$((-1))` | reachable only under a refused arithmetic parent |
| `*syntax.UnaryTest` | `[[ -f x ]]` | reachable only under a refused [[ ]] |
| `*syntax.WhileClause` | `while a; do b; done` | while/until; needs multi-statement scope |
| `*syntax.WordIter` | `for i in a; do b; done` | reachable only under a refused for-loop |

## Not applicable (9)

| node | why no decision |
|------|------------------|
| `*syntax.BraceExp` | only the non-default SplitBraces parser produces it; the translator detects brace expansion in *Lit and refuses there |
| `*syntax.CallArithm` | a zsh-variant node; the translator parses strict bash, which never produces it |
| `*syntax.Comment` | comments are dropped; rc for a one-liner has none |
| `*syntax.File` | the translation unit; holds statements |
| `*syntax.FlagsArithm` | a zsh-variant node (subscript flags); strict bash never produces it |
| `*syntax.RepeatClause` | mksh/zsh `repeat`; strict bash never produces it |
| `*syntax.TestDecl` | a Bats-variant node (`@test`); strict bash never produces it |
| `*syntax.TryClause` | zsh `{ } always { }`; strict bash never produces it |
| `*syntax.Word` | a word is a sequence of parts; the parts carry the decision |

