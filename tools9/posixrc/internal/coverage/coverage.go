// Package coverage defines the soundness boundary of the POSIX->rc translator:
// the map from every mvdan.cc/sh syntax node type to a CLASSIFICATION --
// mapped, refused, or not-applicable -- with a witnessing input for each.
//
// Why this exists.  The translator's soundness over its declared subset cannot
// be *proved* by fuzzing: a corpus that stops finding new bugs has no terminal
// state (see the CEGIS note in docs/posix-rc/RESEARCH.md).  The checkable exit
// criterion is COVERAGE: every node type the parser can produce is either
// mapped (with a case that exercises it) or refused (with a case that shows the
// refusal), and no node type is left unclassified.  When the map closes, "the
// fiber is done" becomes a finite, falsifiable claim instead of "we stopped
// looking".  COVERAGE.md is the human view; coverage_test.go is the machine
// check that the map is complete and honest.
package coverage

import (
	goast "go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Class is how the translator treats a node type.
type Class int

const (
	// Mapped: the translator emits idiomatic rc for it.  A Witness must exist
	// AND must actually be translated (no refusal).
	Mapped Class = iota
	// Refused: the translator returns a *Refusal for it.  A Witness must exist
	// AND must actually be refused -- never silently mistranslated.
	Refused
	// NotApplicable: a node that reaches the translator's tree but carries no
	// dialect decision of its own (e.g. *Word is a container; its parts carry
	// the decisions).  Carries a one-line reason.
	NotApplicable
)

func (c Class) String() string {
	switch c {
	case Mapped:
		return "mapped"
	case Refused:
		return "refused"
	default:
		return "n/a"
	}
}

// Entry is one node type's classification.
type Entry struct {
	Node    string // e.g. "*syntax.CallExpr"
	Class   Class
	Witness string // an input exercising the node; "" only for a blocklisted n/a
	Note    string // short human explanation
}

// Table is the whole map.  It is the single source of truth: the test walks it,
// executes every witness through Translate, and fails if any entry is missing,
// unclassified, mis-classified, or lacks a witness.
var Table = []Entry{
	// ---- containers that carry no dialect decision of their own ----------
	{Node: "*syntax.File", Class: NotApplicable, Note: "the translation unit; holds statements"},
	{Node: "*syntax.Stmt", Class: Mapped, Witness: "ls", Note: "a statement; `&` maps, `!` negation is refused at the Stmt level"},
	{Node: "*syntax.Word", Class: NotApplicable, Note: "a word is a sequence of parts; the parts carry the decision"},
	{Node: "*syntax.Comment", Class: NotApplicable, Note: "comments are dropped; rc for a one-liner has none"},

	// ---- commands: mapped ------------------------------------------------
	{Node: "*syntax.CallExpr", Class: Mapped, Witness: "ls -l /tmp", Note: "the common case: a simple command"},
	{Node: "*syntax.BinaryCmd", Class: Mapped, Witness: "a && b | c", Note: "&&, ||, | (rc spells them the same)"},
	{Node: "*syntax.Assign", Class: Mapped, Witness: "x=1 ls", Note: "VAR=val, both bare and prefix"},
	{Node: "*syntax.Redirect", Class: Mapped, Witness: "ls >o 2>&1 <i", Note: "fd-numbered redirs -> >[2=1] etc."},

	// ---- commands: refused ----------------------------------------------
	{Node: "*syntax.Block", Class: Refused, Witness: "{ ls; }", Note: "brace block; rc has no bare group in command-line scope"},
	{Node: "*syntax.Subshell", Class: Refused, Witness: "(ls)", Note: "rc subshell is `@ { ... }`; refused for now"},
	{Node: "*syntax.IfClause", Class: Refused, Witness: "if a; then b; fi", Note: "if; needs multi-statement scope"},
	{Node: "*syntax.ForClause", Class: Refused, Witness: "for i in a; do b; done", Note: "for; needs multi-statement scope"},
	{Node: "*syntax.WhileClause", Class: Refused, Witness: "while a; do b; done", Note: "while/until; needs multi-statement scope"},
	{Node: "*syntax.CaseClause", Class: Refused, Witness: "case x in a) b;; esac", Note: "rc uses switch"},
	{Node: "*syntax.FuncDecl", Class: Refused, Witness: "f() { ls; }", Note: "function defs; out of command-line scope"},
	{Node: "*syntax.ArithmCmd", Class: Refused, Witness: "((1+2))", Note: "(( )) arithmetic command"},
	{Node: "*syntax.TestClause", Class: Refused, Witness: "[[ -f x ]]", Note: "[[ ]]; rc uses ~ and test"},
	{Node: "*syntax.DeclClause", Class: Refused, Witness: "declare x=1", Note: "declare/local/export; no rc equivalent"},
	{Node: "*syntax.LetClause", Class: Refused, Witness: "let x=1", Note: "let; no rc equivalent"},
	{Node: "*syntax.TimeClause", Class: Refused, Witness: "time ls", Note: "time; no rc equivalent"},
	{Node: "*syntax.CoprocClause", Class: Refused, Witness: "coproc ls", Note: "coproc; no rc equivalent"},

	// ---- word parts: mapped ---------------------------------------------
	{Node: "*syntax.Lit", Class: Mapped, Witness: "echo hello", Note: "a literal word"},
	{Node: "*syntax.SglQuoted", Class: Mapped, Witness: "echo 'a b'", Note: "single quotes; rc's only literal quotes"},
	{Node: "*syntax.DblQuoted", Class: Mapped, Witness: "echo \"a $x\"", Note: "double quotes -> rc single quotes with ^ joins"},
	{Node: "*syntax.ParamExp", Class: Mapped, Witness: "echo $x ${y} $#z $?", Note: "the common forms ($x, ${x}, $#x, $?) map; exotic operators are refused by paramC"},
	{Node: "*syntax.CmdSubst", Class: Mapped, Witness: "echo $(pwd)", Note: "$() and backticks -> `{ }"},
	{Node: "*syntax.ArithmExp", Class: Refused, Witness: "echo $((1+2))", Note: "arithmetic expansion; no rc equivalent"},

	// ---- word parts: refused --------------------------------------------
	{Node: "*syntax.ProcSubst", Class: Refused, Witness: "cat <(ls)", Note: "process substitution"},
	{Node: "*syntax.ExtGlob", Class: Refused, Witness: "echo @(a|b)", Note: "extended globbing"},
	{Node: "*syntax.BraceExp", Class: NotApplicable, Note: "only the non-default SplitBraces parser produces it; the translator detects brace expansion in *Lit and refuses there"},

	// ---- nodes only a non-bash parser variant can produce ---------------
	// The translator parses with the default (strict Bash) variant.  These
	// types exist in the library but strict bash never yields them, so no
	// input reaches them and there is nothing to translate.  They are listed
	// because the universe is derived from the library, not from what bash
	// produces -- an upgrade that made one bash-reachable would land here.
	{Node: "*syntax.RepeatClause", Class: NotApplicable, Note: "mksh/zsh `repeat`; strict bash never produces it"},
	{Node: "*syntax.TryClause", Class: NotApplicable, Note: "zsh `{ } always { }`; strict bash never produces it"},

	// ---- arithmetic nodes: only reachable under a refused parent --------
	{Node: "*syntax.ArrayElem", Class: Refused, Witness: "a=(x y)", Note: "array element; the array literal is refused as a unit"},
	{Node: "*syntax.ArrayExpr", Class: Refused, Witness: "a=(x y)", Note: "array literal; refused (arrays have no rc list-literal equivalent)"},
	{Node: "*syntax.BinaryArithm", Class: Refused, Witness: "$((1+2))", Note: "reachable only under a refused arithmetic parent"},
	{Node: "*syntax.UnaryArithm", Class: Refused, Witness: "$((-1))", Note: "reachable only under a refused arithmetic parent"},
	{Node: "*syntax.ParenArithm", Class: Refused, Witness: "$(((1+2)))", Note: "reachable only under a refused arithmetic parent"},
	{Node: "*syntax.CallArithm", Class: NotApplicable, Note: "a zsh-variant node; the translator parses strict bash, which never produces it"},
	{Node: "*syntax.FlagsArithm", Class: NotApplicable, Note: "a zsh-variant node (subscript flags); strict bash never produces it"},

	// ---- test nodes: only reachable under a refused parent --------------
	{Node: "*syntax.BinaryTest", Class: Refused, Witness: "[[ a && b ]]", Note: "reachable only under a refused [[ ]]"},
	{Node: "*syntax.UnaryTest", Class: Refused, Witness: "[[ -f x ]]", Note: "reachable only under a refused [[ ]]"},
	{Node: "*syntax.ParenTest", Class: Refused, Witness: "[[ ( a ) ]]", Note: "reachable only under a refused [[ ]]"},

	// ---- loop nodes: only reachable under a refused parent ---------------
	{Node: "*syntax.WordIter", Class: Refused, Witness: "for i in a; do b; done", Note: "reachable only under a refused for-loop"},
	{Node: "*syntax.CStyleLoop", Class: Refused, Witness: "for ((i=0;i<3;i++)); do b; done", Note: "reachable only under a refused for-loop"},
	{Node: "*syntax.CaseItem", Class: Refused, Witness: "case x in a) b;; esac", Note: "reachable only under a refused case"},
	{Node: "*syntax.TestDecl", Class: NotApplicable, Note: "a Bats-variant node (`@test`); strict bash never produces it"},
}

// version that produced the table; guarded by the test against go.mod.
const modulePath = "mvdan.cc/sh/v3"

// universe is the sorted set of *syntax.X node type names, discovered by
// parsing the mvdan.cc/sh/v3/syntax module source.  Derived, not hand-written:
// a library upgrade that adds a node type shows up here, and the completeness
// test fails until the new type is classified.
var (
	universeOnce sync.Once
	universeList []string
	universeSet  map[string]bool
	universeErr  error
)

// Universe returns the set of node type names (*syntax.X) declared in the
// mvdan.cc/sh/v3/syntax package.
func Universe() (map[string]bool, error) {
	universeOnce.Do(func() {
		dir, err := moduleDir()
		if err != nil {
			universeErr = err
			return
		}
		universeList, universeErr = scanNodeTypes(filepath.Join(dir, "syntax"))
		if universeErr != nil {
			return
		}
		universeSet = make(map[string]bool, len(universeList))
		for _, n := range universeList {
			universeSet[n] = true
		}
	})
	return universeSet, universeErr
}

// UniverseList returns the sorted slice form (for COVERAGE.md and diffing).
func UniverseList() ([]string, error) {
	_, err := Universe()
	return universeList, err
}

// ModuleVersion returns the resolved mvdan.cc/sh/v3 version, e.g. "v3.15.0".
func ModuleVersion() (string, error) {
	dir, err := moduleDir()
	if err != nil {
		return "", err
	}
	name := filepath.Base(dir)
	if i := strings.LastIndex(name, "@"); i >= 0 {
		return name[i+1:], nil
	}
	return name, nil
}

func moduleDir() (string, error) {
	// The module source lives under $GOMODCACHE; locate it via the standard
	// layout rather than shelling out.
	cache := os.Getenv("GOMODCACHE")
	if cache == "" {
		if out, err := goEnv("GOMODCACHE"); err == nil {
			cache = out
		}
	}
	if cache == "" {
		home, _ := os.UserHomeDir()
		cache = filepath.Join(home, "go", "pkg", "mod")
	}
	// version dir is cache/<path>@<version>; glob it.
	matches, _ := filepath.Glob(filepath.Join(cache, modulePath+"@*"))
	if len(matches) == 0 {
		return "", os.ErrNotExist
	}
	sort.Strings(matches)
	return matches[len(matches)-1], nil
}

// scanNodeTypes parses every .go file in dir and returns the type names that
// implement syntax.Node (have both Pos and End methods with signature ->Pos).
func scanNodeTypes(dir string) ([]string, error) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		return nil, err
	}
	found := map[string]bool{}
	for _, pkg := range pkgs {
		for _, file := range pkg.Files {
			collectNodes(file, found)
		}
	}
	out := make([]string, 0, len(found))
	for n := range found {
		out = append(out, n)
	}
	sort.Strings(out)
	return out, nil
}

// collectNodes finds struct types that have both Pos() and End() methods.
func collectNodes(file *goast.File, found map[string]bool) {
	hasPos := map[string]bool{}
	hasEnd := map[string]bool{}
	for _, d := range file.Decls {
		fn, ok := d.(*goast.FuncDecl)
		if !ok || fn.Recv == nil || len(fn.Recv.List) == 0 {
			continue
		}
		// receiver type name
		t := fn.Recv.List[0].Type
		if star, ok := t.(*goast.StarExpr); ok {
			if id, ok := star.X.(*goast.Ident); ok {
				switch fn.Name.Name {
				case "Pos":
					hasPos[id.Name] = true
				case "End":
					hasEnd[id.Name] = true
				}
			}
		}
	}
	for name := range hasPos {
		if hasEnd[name] {
			found["*syntax."+name] = true
		}
	}
}

// goEnv shells out to `go env KEY` as a last resort.
func goEnv(key string) (string, error) {
	out, err := exec.Command("go", "env", key).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
