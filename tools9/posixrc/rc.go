// Package posixrc translates a defined subset of POSIX/bash command lines to
// idiomatic Plan 9 rc(1).
//
// Design (see docs/posix-rc/RESEARCH.md, epic #23):
//   - front-end: mvdan.cc/sh/v3 parses to a POSIX AST; we map syntax, not text.
//   - the unit is a command line the agent will run, not a script.
//   - fail loud: anything outside the subset is refused, never guessed.
//
// The target grammar and semantics are normative: mnt/sys/src/cmd/rc/syn.y and
// mnt/sys/man/1/rc.
package posixrc

import (
	"fmt"
	"io"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// Refusal is returned when the input uses something outside the translatable
// subset.  It is deliberately distinct from a parse error: a refusal means
// "this has no clean rc equivalent", which is a feature, not a failure.
type Refusal struct {
	Reason string // human-readable
	At     string // the offending construct, best-effort
}

func (r *Refusal) Error() string {
	if r.At != "" {
		return fmt.Sprintf("refused: %s (%s)", r.Reason, r.At)
	}
	return "refused: " + r.Reason
}

// Translate converts one POSIX/bash command line to rc.
// It returns a *Refusal (as error) for out-of-subset input.
func Translate(src string) (string, error) {
	out, _, err := TranslateMap(src)
	return out, err
}

// LineMap pins one rc *output line* to the bash *source line* it came from.
// The correspondence is exact and deterministic, which is what makes it part 1
// of the #31 return-channel framer: "where" in the feedback needs no model.
type LineMap struct {
	RCLine   int    // 1-based line in the rc output
	BashLine int    // 1-based line in the bash input (the statement's start)
	BashText string // the source text of that bash statement, trimmed
}

// TranslateMap is Translate plus the source map: for each line of the emitted
// rc, which bash source line produced it.  Both the rc and the map are D's
// output; neither is a guess.
func TranslateMap(src string) (string, []LineMap, error) {
	src = strings.TrimSpace(src)
	if src == "" {
		return "", nil, &Refusal{Reason: "empty input"}
	}
	f, err := syntax.NewParser().Parse(strings.NewReader(src), "")
	if err != nil {
		return "", nil, fmt.Errorf("parse error: %w", err)
	}
	e := &emitter{srcLines: strings.Split(src, "\n")}
	var b strings.Builder
	if err := e.file(&b, f); err != nil {
		return "", nil, err
	}
	return b.String(), e.map_, nil
}

type emitter struct {
	// inQuote is set while emitting the parts of a bash "..." word: there a
	// parameter expansion is a single string (rc $"x), not a list, so a
	// quoted "$x" must not vanish when x is empty.  "$@" is the exception.
	inQuote bool

	// srcLines holds the original bash source, split on "\n", so the source
	// map can quote the statement a given rc line came from.
	srcLines []string
	// map_ records, per emitted rc line, the bash source line behind it.
	map_ []LineMap
}

// file emits the top-level statements, joined by newlines (rc separates
// commands with newlines or ';'), and records the source map for each emitted
// line.
func (e *emitter) file(b *strings.Builder, f *syntax.File) error {
	for i, st := range f.Stmts {
		if i > 0 {
			b.WriteByte('\n')
		}
		rcLine := strings.Count(b.String(), "\n") + 1
		if err := e.stmt(b, st); err != nil {
			return err
		}
		bl := int(st.Pos().Line())
		e.map_ = append(e.map_, LineMap{
			RCLine:   rcLine,
			BashLine: bl,
			BashText: e.bashLine(bl),
		})
	}
	return nil
}

// bashLine returns the trimmed text of 1-based source line n ("" if absent).
func (e *emitter) bashLine(n int) string {
	if n-1 < 0 || n-1 >= len(e.srcLines) {
		return ""
	}
	return strings.TrimSpace(e.srcLines[n-1])
}

// stmt emits one statement (its command plus trailing redirects).
func (e *emitter) stmt(b *strings.Builder, st *syntax.Stmt) error {
	if st.Negated {
		// bash `! cmd` is out of subset (rc has no direct equivalent here).
		return &Refusal{Reason: "`!` negation is not supported", At: "!"}
	}
	if st.Background {
		// `cmd &` -> rc `cmd &` is valid and idiomatic.
		if err := e.cmd(b, st.Cmd); err != nil {
			return err
		}
		b.WriteString(" &")
	} else {
		if err := e.cmd(b, st.Cmd); err != nil {
			return err
		}
	}
	// redirects attached to the statement, left to right
	for _, r := range st.Redirs {
		s, err := e.redir(r)
		if err != nil {
			return err
		}
		b.WriteByte(' ')
		b.WriteString(s)
	}
	return nil
}

func (e *emitter) cmd(b *strings.Builder, c syntax.Command) error {
	switch x := c.(type) {
	case *syntax.CallExpr:
		return e.call(b, x)
	case *syntax.BinaryCmd:
		return e.binary(b, x)
	case *syntax.Block:
		// { ... } is out of subset for a single command line.
		return &Refusal{Reason: "brace block `{ ... }` is not supported", At: "{}"}
	case *syntax.Subshell:
		// ( ... ) -> rc subshell is `@ { ... }`; refuse for now.
		return &Refusal{Reason: "subshell `( ... )` is not yet supported", At: "()"}
	case *syntax.IfClause:
		return &Refusal{Reason: "`if` is not supported (command-line scope)", At: "if"}
	case *syntax.ForClause:
		return &Refusal{Reason: "`for` is not supported (command-line scope)", At: "for"}
	case *syntax.WhileClause:
		return &Refusal{Reason: "`while`/`until` is not supported (command-line scope)", At: "while"}
	case *syntax.CaseClause:
		return &Refusal{Reason: "`case` is not supported; rc uses `switch`", At: "case"}
	case *syntax.FuncDecl:
		return &Refusal{Reason: "function definitions are not supported (command-line scope)", At: "fn"}
	case *syntax.ArithmCmd:
		return &Refusal{Reason: "`(( ))` arithmetic is not supported", At: "(( ))"}
	case *syntax.TestClause:
		return &Refusal{Reason: "`[[ ]]` is not supported; rc uses `~` and `test`", At: "[[ ]]"}
	case *syntax.LetClause:
		return &Refusal{Reason: "`let` is not supported", At: "let"}
	case *syntax.DeclClause:
		return &Refusal{Reason: "`declare`/`local`/`export` is not supported", At: "decl"}
	case *syntax.TimeClause:
		return &Refusal{Reason: "`time` is not supported", At: "time"}
	case *syntax.CoprocClause:
		return &Refusal{Reason: "`coproc` is not supported", At: "coproc"}
	case nil:
		return nil
	default:
		return &Refusal{Reason: fmt.Sprintf("unsupported construct %T", c)}
	}
}

// call emits a simple command: assignments, then args, then redirects.
func (e *emitter) call(b *strings.Builder, c *syntax.CallExpr) error {
	// bash's `:` is a no-op builtin; rc has none (it would fail as a missing
	// command), but rc's `true` is exactly that no-op.  With no redirects
	// `: > f` becomes `true > f`, which truncates the file like bash.
	if len(c.Assigns) == 0 && len(c.Args) >= 1 && bareWord(c.Args[0]) == ":" {
		b.WriteString("true")
		for _, w := range c.Args[1:] {
			b.WriteByte(' ')
			if err := e.word(b, w); err != nil {
				return err
			}
		}
		return nil
	}
	// bash's `read v` reads a stdin line into $v; Plan 9's `read` is a
	// different program (it prints file heads).  Emitting `read v` would run
	// the wrong command, so refuse.
	if len(c.Args) >= 1 && bareWord(c.Args[0]) == "read" {
		return &Refusal{Reason: "`read` (bash's stdin read) has no rc equivalent; Plan 9 `read` is a different command", At: "read"}
	}
	// `set` is a bash *builtin* with no rc counterpart: rc has no shell
	// options (no `set -e`, `set -u`, `set -o pipefail`) and its `set` is not a
	// command at all.  Passing it through emits valid rc that names a missing
	// program -- the silent-corruption shape of #31.  Refuse so the authored
	// bash is corrected, not run broken.
	if len(c.Args) >= 1 && bareWord(c.Args[0]) == "set" {
		return &Refusal{Reason: "`set` is a bash builtin with no rc equivalent (rc has no shell options)", At: "set"}
	}
	// rc has no `unset` builtin; the idiom is `NAME=()`, which empties the
	// variable (and, if it was exported, removes it from the environment).
	// Only rewrite when *every* operand is a bare name -- else leave it and
	// let the downstream `unset: not found` surface.
	if len(c.Assigns) == 0 && len(c.Args) >= 2 && bareWord(c.Args[0]) == "unset" {
		names := make([]string, 0, len(c.Args)-1)
		ok := true
		for _, w := range c.Args[1:] {
			n := bareWord(w)
			if n == "" {
				ok = false
				break
			}
			names = append(names, n)
		}
		if ok {
			for i, n := range names {
				if i > 0 {
					b.WriteByte(' ')
				}
				b.WriteString(n)
				b.WriteString("=()")
			}
			return nil
		}
	}
	// A prefix assignment (`X=new cmd`) is applied to the command's
	// environment.  bash expands the *arguments* first, so `X=new echo $X`
	// prints the old $X; rc assigns first, so it prints "new".  Where the
	// assigned name is also read in the args the two differ -- refuse.
	if len(c.Assigns) > 0 {
		names := map[string]bool{}
		for _, a := range c.Assigns {
			names[a.Name.Value] = true
		}
		for _, w := range c.Args {
			if wordRefs(w, names) {
				return &Refusal{Reason: "a prefix assignment read in the same command (`X=new cmd $X`) expands differently in rc; use two statements", At: "VAR=... cmd"}
			}
		}
	}
	// Assignments: `VAR=val cmd` -> rc `VAR=val cmd` (bare `=` is rc's assign).
	for i, a := range c.Assigns {
		if i > 0 {
			b.WriteByte(' ')
		}
		if err := e.assign(b, a); err != nil {
			return err
		}
	}
	if len(c.Assigns) > 0 && len(c.Args) > 0 {
		b.WriteByte(' ')
	}
	for i, w := range c.Args {
		if i > 0 {
			b.WriteByte(' ')
		}
		if err := e.word(b, w); err != nil {
			return err
		}
	}
	return nil
}

func (e *emitter) assign(b *strings.Builder, a *syntax.Assign) error {
	if a.Append {
		return &Refusal{Reason: "`+=` append-assign is not supported", At: a.Name.Value + "+="}
	}
	if a.Array != nil {
		// `a=(x y)` -- an array literal.  Ignoring Assign.Array would emit
		// `a=''`, silently dropping the elements.  Refuse.
		return &Refusal{Reason: "array assignment is not supported", At: a.Name.Value + "=(...)"}
	}
	if a.Index != nil {
		return &Refusal{Reason: "array assignment is not supported", At: a.Name.Value + "[...]"}
	}
	if a.Name == nil {
		return &Refusal{Reason: "anonymous assignment", At: "="}
	}
	b.WriteString(a.Name.Value)
	b.WriteByte('=')
	if a.Value == nil {
		b.WriteString("''") // rc: empty assignment
		return nil
	}
	// rc does NOT glob an assignment RHS, and neither does bash; force any
	// glob bytes literal so `x=*` stays the string "*" (as in bash).
	return e.wordNoGlob(b, a.Value)
}

// binary emits `a && b`, `a || b`, `a | b`.
func (e *emitter) binary(b *strings.Builder, c *syntax.BinaryCmd) error {
	if err := e.stmt(b, c.X); err != nil {
		return err
	}
	switch c.Op {
	case syntax.AndStmt:
		b.WriteString(" && ")
	case syntax.OrStmt:
		b.WriteString(" || ")
	case syntax.Pipe:
		b.WriteString(" | ")
	default:
		return &Refusal{Reason: fmt.Sprintf("unsupported binary operator %v", c.Op)}
	}
	return e.stmt(b, c.Y)
}

// redir maps a bash redirection to rc.  rc redirects by fd in brackets and
// applies them left to right, exactly as bash does, so order is preserved.
//
//	bash `>f`      -> rc `>f`
//	bash `>>f`     -> rc `>>f`
//	bash `<f`      -> rc `<f`
//	bash `2>f`     -> rc `>[2]f`
//	bash `2>&1`    -> rc `>[2=1]`
//	bash `1>&2`    -> rc `>[1=2]`
//	bash `&>f`     -> rc `>f >[2=1]`  (both streams; left to right)
func (e *emitter) redir(r *syntax.Redirect) (string, error) {
	var b strings.Builder
	fd := ""
	if r.N != nil {
		fd = r.N.Value
	}
	switch r.Op {
	case syntax.RdrOut: // >word
		e.emitFd(&b, fd, ">")
	case syntax.AppOut: // >>word
		e.emitFd(&b, fd, ">>")
	case syntax.RdrIn: // <word
		e.emitFd(&b, fd, "<")
	case syntax.RdrInOut: // <>word
		e.emitFd(&b, fd, "<>")
	case syntax.DplOut: // n>&m  (dup output fd)
		return e.dup(fd, r.Word, ">")
	case syntax.DplIn: // n<&m  (dup input fd)
		return e.dup(fd, r.Word, "<")
	case syntax.RdrAll, syntax.AppAll: // &>word / &>>word (redirect both)
		var w strings.Builder
		if err := e.word(&w, r.Word); err != nil {
			return "", err
		}
		op := ">"
		if r.Op == syntax.AppAll {
			op = ">>"
		}
		// stdout to file, then stderr to stdout (order matters: left to right)
		return op + w.String() + " >[2=1]", nil
	case syntax.RdrClob, syntax.AppClob: // >|word / >>|word  (clobber)
		// no clean rc equivalent of clobber-by-explicit-op; plain append/out
		// is the same effect in rc (rc has no noclobber default).
		if r.Op == syntax.RdrClob {
			e.emitFd(&b, fd, ">")
		} else {
			e.emitFd(&b, fd, ">>")
		}
	case syntax.Hdoc: // <<eof
		return "", &Refusal{Reason: "here-document `<<` is not supported", At: "<<"}
	case syntax.DashHdoc:
		return "", &Refusal{Reason: "here-document `<<-` is not supported", At: "<<-"}
	case syntax.WordHdoc: // <<<word
		return "", &Refusal{Reason: "here-string `<<<` is not supported; rc uses a pipe", At: "<<<"}
	default:
		return "", &Refusal{Reason: fmt.Sprintf("unsupported redirection %v", r.Op)}
	}
	var w strings.Builder
	if err := e.word(&w, r.Word); err != nil {
		return "", err
	}
	b.WriteString(w.String())
	return b.String(), nil
}

// emitFd writes `OP[fd]word` handling the optional fd qualifier.
func (e *emitter) emitFd(b *strings.Builder, fd, op string) {
	if fd == "" || fd == "1" && op == ">" {
		b.WriteString(op)
		return
	}
	if fd == "" {
		b.WriteString(op)
		return
	}
	b.WriteString(op)
	b.WriteByte('[')
	b.WriteString(fd)
	b.WriteByte(']')
}

// dup handles `n>&m` -> rc `>[n=m]` and `n<&m` -> rc `<[n=m]`.
func (e *emitter) dup(fd string, w *syntax.Word, op string) (string, error) {
	var b strings.Builder
	// the word must be a literal number (or `-` to close)
	if w == nil || len(w.Parts) != 1 {
		return "", &Refusal{Reason: "`>&` to a non-literal fd is not supported", At: op + "&"}
	}
	lit, ok := w.Parts[0].(*syntax.Lit)
	if !ok {
		return "", &Refusal{Reason: "`>&` to a non-literal fd is not supported", At: op + "&"}
	}
	tgt := lit.Value
	lfd := fd
	if lfd == "" {
		lfd = "1"
	}
	if op == "<" {
		// `n<&m` -> `<[n=m]`; `0<&m` -> `<[0=m]`
		fmt.Fprintf(&b, "<[%s=%s]", lfd, tgt)
	} else {
		fmt.Fprintf(&b, ">[%s=%s]", lfd, tgt)
	}
	return b.String(), nil
}

// word emits a word.  Multiple parts mean concatenation in the source with no
// intervening space; rc makes that explicit with the caret operator `^`.
func (e *emitter) word(b *strings.Builder, w *syntax.Word) error {
	if w == nil {
		return nil
	}
	concat := len(w.Parts) > 1
	for i, p := range w.Parts {
		if i > 0 {
			b.WriteByte('^') // free caret, made explicit
		}
		if err := e.partC(b, p, concat); err != nil {
			return err
		}
	}
	return nil
}

// wordNoGlob is word() for contexts where rc must not glob (assignment RHS).
func (e *emitter) wordNoGlob(b *strings.Builder, w *syntax.Word) error {
	if w == nil {
		return nil
	}
	for i, p := range w.Parts {
		if i > 0 {
			b.WriteByte('^')
		}
		if lit, ok := p.(*syntax.Lit); ok {
			emitUnquoted(b, lit.Value, true)
			continue
		}
		if err := e.part(b, p); err != nil {
			return err
		}
	}
	return nil
}

// dblQuoted emits the rc equivalent of a bash "..." word.  Literal runs are
// single-quoted only when they need it; expansions are unquoted (rc variables
// are list-safe and not re-globbed) and joined to adjacent literals with ^.
func (e *emitter) dblQuoted(b *strings.Builder, q *syntax.DblQuoted) error {
	// Inside bash "..." every expansion is a single string, so param() emits
	// rc's $"x form (which cannot vanish when the value is empty).  "$@" is
	// the exception -- it stays a list -- and paramC handles that.  Nested
	// quotes (a $( ) containing "...") save and restore the flag.
	defer func(old bool) { e.inQuote = old }(e.inQuote)
	e.inQuote = true
	// split into literal runs and expansions
	type seg struct {
		lit   string
		isLit bool
	}
	var segs []seg
	flush := func() {}
	_ = flush
	var cur strings.Builder
	haveCur := false
	emitExp := func(p syntax.WordPart) error {
		if haveCur {
			segs = append(segs, seg{lit: cur.String(), isLit: true})
			cur.Reset()
			haveCur = false
		}
		// render expansion into a temp builder.  Inside "..." a param joined to
		// a literal is concatenated with ^, so use the null-safe form; a bare
		// expansion (no neighbours) stays plain.
		var tb strings.Builder
		joined := haveCur || len(segs) > 0 || len(q.Parts) > 1
		if err := e.partC(&tb, p, joined); err != nil {
			return err
		}
		segs = append(segs, seg{lit: tb.String(), isLit: false})
		return nil
	}
	for _, p := range q.Parts {
		if lit, ok := p.(*syntax.Lit); ok {
			cur.WriteString(lit.Value)
			haveCur = true
			continue
		}
		if err := emitExp(p); err != nil {
			return err
		}
	}
	if haveCur {
		segs = append(segs, seg{lit: cur.String(), isLit: true})
	}
	// An empty "" (DblQuoted with no parts) contributes no segment, and the
	// enclosing word joins the remaining parts with ^ -- so `echo ""a""`
	// would emit `^a^`, a syntax error.  Emit two quotes for the empty
	// string so the join is well formed and the value is unchanged.
	if len(segs) == 0 {
		b.WriteString("''")
		return nil
	}
	for i, sg := range segs {
		if i > 0 {
			b.WriteByte('^')
		}
		if sg.isLit {
			// globs are inert inside bash ""; the run is a plain string, so
			// unescape (bash-"" rules) then quote it whole -- do NOT re-run
			// the unquoted-glob machinery, which would eat a literal backslash.
			b.WriteString(rcQuoteLit(unescapeQuoted(sg.lit)))
		} else {
			b.WriteString(sg.lit)
		}
	}
	return nil
}

func (e *emitter) part(b *strings.Builder, p syntax.WordPart) error {
	return e.partC(b, p, false)
}

// partC is part() with a flag saying the part is joined to a neighbour with ^.
// In that position an rc `$x` that is unset or empty raises "null list in
// concatenation", where bash yields the empty string; the flag makes param()
// pick rc's null-safe form.
func (e *emitter) partC(b *strings.Builder, p syntax.WordPart, concat bool) error {
	switch x := p.(type) {
	case *syntax.Lit:
		if hasBraceExpansion(x.Value) {
			return &Refusal{Reason: "brace expansion `{a,b}`/`{1..3}` is not supported", At: "{...}"}
		}
		// an *unquoted* bash literal: interpret POSIX backslash escapes and
		// keep globs active (a bare * ? [ stays a pattern in rc too).
		if home, ok := tildeHome(x.Value); ok {
			// bash expands a leading ~/ (rc has no tilde): use rc's $home.
			fmt.Fprintf(b, "$home%s", home)
			return nil
		}
		if tildeUser(x.Value) {
			return &Refusal{Reason: "`~user` home lookup is not supported", At: "~user"}
		}
		emitUnquoted(b, x.Value, false)
	case *syntax.SglQuoted:
		// rc single quotes: '' escapes a quote; contents are literal.
		if x.Dollar {
			return &Refusal{Reason: "`$'...'` ANSI-C quoting is not supported", At: "$'...'"}
		}
		b.WriteByte('\'')
		b.WriteString(strings.ReplaceAll(x.Value, "'", "''"))
		b.WriteByte('\'')
	case *syntax.DblQuoted:
		// rc has NO double-quote syntax: a quoted word is single-quoted
		// (rc(1)).  A bash "..." is therefore mapped to rc single quotes,
		// with any expansions concatenated out of the quotes via ^, e.g.
		//   bash "date is $(cmd)"  ->  rc 'date is '^`{cmd}
		// We only emit quotes where the literal actually needs them.
		return e.dblQuoted(b, x)
	case *syntax.ParamExp:
		return e.paramC(b, x, concat)
	case *syntax.CmdSubst:
		//
		return e.cmdSubst(b, x, concat)
	case *syntax.ArithmExp:
		return &Refusal{Reason: "`$(( ))` arithmetic expansion is not supported", At: "$(( ))"}
	case *syntax.ProcSubst:
		return &Refusal{Reason: "process substitution is not supported", At: "<()"}
	case *syntax.ExtGlob:
		return &Refusal{Reason: "extended globbing is not supported", At: "@()"}
	case *syntax.BraceExp:
		return &Refusal{Reason: "brace expansion `{a,b}` is not supported", At: "{,}"}
	default:
		return &Refusal{Reason: fmt.Sprintf("unsupported word part %T", p)}
	}
	return nil
}

// param maps a POSIX parameter expansion to rc.  rc variables are lists, so
// several bash forms have a different idiomatic shape; where the mapping is not
// clean we refuse rather than guess.
func (e *emitter) param(b *strings.Builder, p *syntax.ParamExp) error {
	return e.paramC(b, p, false)
}

func (e *emitter) paramC(b *strings.Builder, p *syntax.ParamExp, concat bool) error {
	// `${#x}` -> `$#x`
	if p.Length {
		fmt.Fprintf(b, "$#%s", p.Param.Value)
		return nil
	}
	// `${x}` / `$x` -> `$x`
	// Special bash params, mapped to rc's idioms:
	//   `$?`->`$status`  `$@`/`$*`->`$*`  `$#`->`$#*`  `$$`->`$pid`
	//   `$!`->`$apid`    `$0`->`$0` (rc leaves it as the script name)
	name := p.Param.Value
	isAt := name == "@" // "$@" is the separate args (a list), not one string
	switch name {
	case "@", "*":
		name = "*"
	case "?":
		name = "status"
	case "#":
		// bash `$#` is the argument *count*; rc spells that `$#*`
		// (`$#x` is the length of $x, a different thing).
		name = "#*"
	case "$":
		// bash `$$` is the shell PID; rc's is `$pid` (`$$` is a syntax error).
		name = "pid"
	case "!":
		// bash `$!` is the last background PID; rc's is `$apid`.
		name = "apid"
	}
	// any operator (default/assign/error/trim) is out of subset
	if p.Exp != nil {
		return &Refusal{Reason: "parameter operator `${x:-...}` etc. is not supported", At: "$" + name}
	}
	if p.Index != nil {
		return &Refusal{Reason: "array subscript is not supported", At: "$" + name + "[...]"}
	}
	if p.Slice != nil {
		return &Refusal{Reason: "substring expansion is not supported", At: "$" + name + ":..."}
	}
	if p.Repl != nil {
		return &Refusal{Reason: "parameter substitution `${x/a/b}` is not supported", At: "$" + name}
	}
	// rc `$x` is a list; joined with ^ an empty/unset value is a hard error.
	// rc's `$"x` form is a single string, empty when unset -- bash's "..." is
	// exactly that (a quoted expansion is one string, never a list), and it is
	// also the null-safe form for a concatenation.  Use it whenever the word is
	// quoted or joined; "$@" is the exception -- it stays a list.
	// A bare `$*` (a list) is correct only for a whole-word "$@"; anywhere a
	// quote or a concatenation makes bash join it into one string, use $"*.
	// (Unquoted x$@y is the same: bash joins it, rc must too.)
	if (concat || (e.inQuote && !isAt)) && name != "#*" {
		fmt.Fprintf(b, "$\"%s", name)
		return nil
	}
	fmt.Fprintf(b, "$%s", name)
	return nil
}

// tildeHome recognises bash's leading-tilde expansion in an unquoted literal
// (`~`, `~/x`) and returns the remainder after `~` (so rc can use `$home`).
// A bare `~name` is a user lookup, which rc cannot do; it is left alone.
// tildeHome recognises bash's leading-tilde expansion in an unquoted literal
// (`~`, `~/x`) and returns the remainder after `~` (so rc can use `$home`).
// A bare `~name` is a user lookup, which rc cannot do; the caller refuses it.
func tildeHome(s string) (string, bool) {
	if s == "~" {
		return "", true
	}
	if len(s) > 1 && s[0] == '~' && s[1] == '/' {
		return s[1:], true
	}
	return "", false
}

// tildeUser reports whether an unquoted literal is a bash `~name` user lookup
// (a leading ~ not followed by /), which rc has no way to expand.
func tildeUser(s string) bool {
	return len(s) > 1 && s[0] == '~' && s[1] != '/'
}

// cmdSubst maps `$(cmd)` to rc's backquote “ `{cmd} “.
func (e *emitter) cmdSubst(b *strings.Builder, c *syntax.CmdSubst, concat bool) error {
	// A command substitution inside bash "..." is a *single string* (word
	// splitting is off, internal newlines kept).  rc's `{cmd} is a list that
	// is split on whitespace -- and $"var only rejoins with spaces, losing
	// newlines -- so rc cannot express it faithfully.  Refuse rather than
	// emit something that silently differs (e.g. "$(ls)").
	if e.inQuote {
		return &Refusal{Reason: `a command substitution inside "..." is not supported: rc's ` + "`{cmd}`" + ` is a list, bash's is one string`, At: "$()"}
	}
	if concat {
		return &Refusal{Reason: "a command substitution joined to text (`a$(cmd)b`) is not supported: rc expands it as a list, bash as one string", At: "$()"}
	}
	if len(c.Stmts) == 0 {
		return &Refusal{Reason: "empty command substitution", At: "$()"}
	}
	b.WriteString("`{")
	sub := &emitter{}
	var inner strings.Builder
	for i, st := range c.Stmts {
		if i > 0 {
			inner.WriteByte(';')
		}
		if err := sub.stmt(&inner, st); err != nil {
			return err
		}
	}
	b.WriteString(inner.String())
	b.WriteString("}")
	return nil
}

var _ = io.Discard

// bareWord returns the literal text of a word that is a single unquoted Lit
// with no escapes (e.g. a command name or a variable name), or "" otherwise.
func bareWord(w *syntax.Word) string {
	if len(w.Parts) != 1 {
		return ""
	}
	lit, ok := w.Parts[0].(*syntax.Lit)
	if !ok || lit.Value == "" {
		return ""
	}
	if strings.ContainsAny(lit.Value, "\\'\"$`") {
		return ""
	}
	return lit.Value
}

// hasBraceExpansion reports whether an unquoted literal contains a bash brace
// expansion -- `{a,b}` or `{1..3}`.  bash expands these to a list; rc has no
// such syntax and would take the braces literally, so the translator refuses
// rather than emit a silently-wrong command.  A `{` with no matching `}` (or
// one whose body has neither a comma nor `..`) is not an expansion, and rc
// quotes a stray brace anyway.
func hasBraceExpansion(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] != '{' {
			continue
		}
		for j := i + 1; j < len(s); j++ {
			if s[j] == '}' {
				body := s[i+1 : j]
				if strings.ContainsAny(body, ",") || strings.Contains(body, "..") {
					return true
				}
				i = j
				break
			}
		}
	}
	return false
}

// wordRefs reports whether a word expands any of the given variable names
// ($X, ${X}, or "$X").  Used to detect a prefix assignment whose name is also
// read in the same command -- where bash and rc disagree on the value.
func wordRefs(w *syntax.Word, names map[string]bool) bool {
	if w == nil {
		return false
	}
	found := false
	syntax.Walk(w, func(n syntax.Node) bool {
		if pe, ok := n.(*syntax.ParamExp); ok && names[pe.Param.Value] {
			found = true
			return false
		}
		return true
	})
	return found
}
