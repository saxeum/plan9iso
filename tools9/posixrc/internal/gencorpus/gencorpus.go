// Package gencorpus is the L7 corpus generator (#26): a seeded, Csmith-style
// random generator of VALID POSIX command sequences, for DIFFERENTIAL testing
// of the translator (bash in, rc out) against the 9front guest.
//
// The Csmith rule is the whole design constraint: a generated case is only
// *counted* when its bash<->rc equivalence is DECIDABLE.  Where equivalence is
// undecidable the generator EXCLUDES the case (it is not a bug, it is out of
// scope).  Decidability is enforced structurally, before a line is emitted:
//
//   - a fixed, small VOCABULARY of commands whose output is byte-identical on
//     GNU coreutils and 9front for the inputs used here (echo, cat, wc, tr,
//     sort, uniq, sed, grep, seq, tail -- NOT ls/date/ps/awk, which depend on
//     locale, ordering or format we do not model);
//   - a fixed OPERAND ALPHABET (words of [a-z0-9]), so no quoting/encoding
//     question arises;
//   - a GRAMMAR of constructs whose rc semantics equal bash's for these forms
//     (simple command, `|` pipeline, `;`/`&&` sequence, `> file && cat file`,
//     `2>&1`, assignment + `"$V"` expansion) -- and nothing else.
//
// Anything outside that closure is refused by the generator itself (see
// Decidable), so the corpus it emits is a *decidable* corpus by construction.
// The differential harness (internal/oracle's TestGeneratedGuestDifferential,
// and tests/gediff.sh for a quick standalone run) treats any bash/rc output
// divergence on this corpus as a real translator bug -- equivalence was
// decidable.
//
// wc is a TERMINAL stage only: 9front's wc pads its counts ("      4") where
// GNU does not ("4"); normalising the final output absorbs that, but a wc
// feeding a later stage turns the padding into data of differing byte length --
// an undecidable composition the guard excludes.
package gencorpus

import (
	"fmt"
	"math/rand"
	"strings"
)

// wordPool are the literal words the generator may use as operands.  Kept to
// [a-z0-9] so both systems see identical bytes and no quoting is implied.
var wordPool = []string{
	"alpha", "bravo", "charlie", "delta", "echo", "foxtrot", "golf", "hotel",
	"india", "kilo", "x", "y", "z", "v1", "v2", "a1", "b2", "one", "two",
	"three", "red", "green", "blue",
}

// files are staged in the run dir by the harness; the generator may only read
// these names, with known contents, so reads are deterministic.
var readFiles = []string{"f1.txt", "f2.txt"}

// patterns are grep/sed-safe patterns over the word alphabet.
var patterns = []string{"a", "o", "e", "1", "al", "x"}

type gen struct {
	r        *rand.Rand
	maxDepth int
}

// sequence builds one line: 1-3 statements joined by `;` or `&&`.
//
// It sometimes opens with an ASSIGNMENT whose value is a pool word; a later
// double-quoted echo of that variable then exercises D's REAL transforms
// (double quotes -> rc single quotes, `$V` -> `$"V`, `^` joins), not just the
// identity mapping a plain `echo word` produces.  The assignment always
// succeeds and the variable name is fixed per line, so the semantics are the
// same in bash and rc.
func (g *gen) sequence() string {
	var b strings.Builder
	varName := ""
	if g.r.Intn(3) == 0 {
		varName = "V"
		b.WriteString(varName)
		b.WriteString("=")
		b.WriteString(wordPool[g.r.Intn(len(wordPool))])
		b.WriteString("; ")
	}
	parts := 1 + g.r.Intn(3)
	for i := 0; i < parts; i++ {
		if i > 0 {
			b.WriteString(" && ") // each statement succeeds, so && is deterministic
		}
		b.WriteString(g.statement(varName))
	}
	return b.String()
}

// statement is a pipeline, or a quoted echo that exercises D's transforms.
func (g *gen) statement(varName string) string {
	switch g.r.Intn(6) {
	case 0:
		// double-quoted echo of the line's variable (real D transform), or a
		// literal if this line has no variable.
		if varName != "" {
			return fmt.Sprintf("echo \"V=$%s\"", varName)
		}
		return fmt.Sprintf("echo \"%s\"", wordPool[g.r.Intn(len(wordPool))])
	case 1:
		// quoted sentinel: 'name=value', byte-identical both sides
		return fmt.Sprintf("echo \"n=%s\"", wordPool[g.r.Intn(len(wordPool))])
	case 2:
		// redirect the combined streams (D rewrites 2>&1 -> >[2=1]); a
		// producer always writes stdout, so this is observable and decidable.
		return fmt.Sprintf("echo %s 2>&1", wordPool[g.r.Intn(len(wordPool))])
	case 3:
		// write to a file, then read it back in the SAME line so the effect is
		// observable without cross-line state.
		return g.pipeline() + " > out.txt && cat out.txt"
	default:
		return g.pipeline()
	}
}

// pipeline joins 1..maxDepth compatible stages with '|'.
//
// NB: wc is NOT in the grammar.  The oracle's normalisation trims only TRAILING
// whitespace, and 9front's wc PADS its counts ("      4") where GNU does not
// ("4") -- so wc output is not byte-equivalent under the oracle's rule, and
// whether that counts is a formatting question the translator does not own.
// Under the Csmith rule that makes wc undecidable, so it is EXCLUDED rather
// than counted as a bug.  (A wc feeding a later stage is worse still: the
// padding becomes data of differing length.)  The remaining vocabulary --
// echo, cat, seq, tr, sort, uniq, sed, tail -- is byte-identical on both
// systems and so carries the differential test.
func (g *gen) pipeline() string {
	stages := 1 + g.r.Intn(g.maxDepth)
	out := []string{}
	// first stage must be a PRODUCER (echo/cat/seq) so downstream stages get input
	out = append(out, g.producer())
	for i := 1; i < stages; i++ {
		out = append(out, g.filter())
	}
	return strings.Join(out, " | ")
}

// producer emits lines to stdout: echo/cat/seq.
func (g *gen) producer() string {
	switch g.r.Intn(3) {
	case 0:
		ws := []string{}
		k := 1 + g.r.Intn(4)
		for i := 0; i < k; i++ {
			ws = append(ws, wordPool[g.r.Intn(len(wordPool))])
		}
		return "echo " + strings.Join(ws, " ")
	case 1:
		return "cat " + readFiles[g.r.Intn(len(readFiles))]
	default:
		return fmt.Sprintf("seq %d", 1+g.r.Intn(6))
	}
}

// filter transforms lines and is NOT terminal: tr/sort/uniq/sed/tail.
// Deliberately excludes wc (padding is not a filter-safe transform).
func (g *gen) filter() string {
	switch g.r.Intn(6) {
	case 0:
		return "tr a-z A-Z"
	case 1:
		return "tr A-Z a-z"
	case 2:
		return "sort"
	case 3:
		return "uniq"
	case 4:
		return fmt.Sprintf("sed -n %dp", 1+g.r.Intn(3))
	default:
		return "tail -n " + fmt.Sprint(1+g.r.Intn(3))
	}
}

// --- decidability guard (the Csmith rule, applied structurally) ---------------

// allowedNames is the command vocabulary whose output is byte-identical on both
// systems for the inputs the grammar produces.  Anything else is excluded.
var allowedNames = map[string]bool{
	"echo": true, "cat": true, "tr": true, "sort": true,
	"uniq": true, "sed": true, "seq": true, "tail": true,
}

// decidable reports whether a generated line is in the decidable set: every
// command name is in the vocabulary, every flag is one we model, and every
// operand is drawn from the safe alphabet.  It is deliberately conservative: a
// line it is unsure about is EXCLUDED, never tested.
//
// It recognises the exact token shapes the grammar emits -- a leading
// assignment, a `2>&1` redirect, a double-quoted echo of the line's variable or
// a literal, short flags, numbers, `Np`, the word pool, and the known file
// names -- and rejects anything else, so a hand-edit or a future grammar change
// that leaves the decidable closure is caught here rather than mis-tested.
func decidable(line string) bool {
	if strings.TrimSpace(line) == "" {
		return false
	}
	// Split into simple commands.  Handle `2>&1` as a unit first, then the
	// separators, so the redirect is not mistaken for a stray `&`.
	work := strings.ReplaceAll(line, "2>&1", " REDIR ")
	repl := strings.NewReplacer("&&", "\n", "|", "\n", ">", "\n", ";", "\n")
	cmds := []string{}
	for _, seg := range strings.Split(repl.Replace(work), "\n") {
		seg = strings.TrimSpace(seg)
		if seg != "" {
			cmds = append(cmds, seg)
		}
	}
	sawCmd := false
	for _, seg := range cmds {
		toks := strings.Fields(seg)
		if len(toks) == 0 {
			continue
		}
		// a bare redirect-only segment (after splitting on `>`) is the RHS of a
		// `> out.txt`; it is the output file name, which we allow.
		if len(toks) == 1 && toks[0] == "out.txt" {
			continue
		}
		name := toks[0]
		// leading assignment: NAME=word
		if isAssignment(name) {
			sawCmd = true
			for _, t := range toks[1:] {
				if !safeOperand(t) {
					return false
				}
			}
			continue
		}
		if !allowedNames[name] {
			return false // unknown/unsafe command
		}
		sawCmd = true
		for _, t := range toks[1:] {
			if t == "REDIR" {
				continue
			}
			if !safeOperand(t) {
				return false
			}
		}
	}
	return sawCmd
}

// isAssignment reports the fixed `V=<poolword>` assignment the grammar emits.
func isAssignment(t string) bool {
	if !strings.HasPrefix(t, "V=") {
		return false
	}
	val := strings.TrimPrefix(t, "V=")
	for _, w := range wordPool {
		if val == w {
			return true
		}
	}
	return false
}

// safeOperand allows only the flags and operands the grammar emits: short flags,
// numeric arguments, our word alphabet, the known file names, the output file
// name, `Np` for sed -- and a double-quoted string whose body is only
// `V=$V`, `n=<word>` or a bare pool word (the quoted-echo forms).
func safeOperand(t string) bool {
	if t == "out.txt" || t == "REDIR" {
		return true
	}
	for _, f := range readFiles {
		if t == f {
			return true
		}
	}
	switch t {
	case "-l", "-w", "-c", "-n", "a-z", "A-Z":
		return true
	}
	if strings.HasSuffix(t, "p") && isDigits(strings.TrimSuffix(t, "p")) {
		return true
	}
	if isDigits(t) {
		return true
	}
	for _, w := range wordPool {
		if t == w {
			return true
		}
	}
	if safeQuoted(t) {
		return true
	}
	return false
}

// safeQuoted accepts exactly the double-quoted bodies the grammar emits.
func safeQuoted(t string) bool {
	if len(t) < 2 || !strings.HasPrefix(t, `"`) || !strings.HasSuffix(t, `"`) {
		return false
	}
	body := t[1 : len(t)-1]
	if body == "V=$V" {
		return true
	}
	if strings.HasPrefix(body, "n=") {
		for _, w := range wordPool {
			if body == "n="+w {
				return true
			}
		}
		return false
	}
	for _, w := range wordPool {
		if body == w {
			return true
		}
	}
	return false
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// Corpus returns up to n decidable sequences for the given seed.  It is the
// public entry point: callers (the oracle test, the CLI) get a reproducible,
// decidable corpus without touching the grammar.
func Corpus(seed int64, n int) []string {
	g := &gen{r: rand.New(rand.NewSource(seed)), maxDepth: 3}
	out := make([]string, 0, n)
	for len(out) < n {
		s := g.sequence()
		if s == "" || !Decidable(s) {
			continue // EXCLUDE: undecidable -- not a bug (Csmith rule)
		}
		out = append(out, s)
	}
	return out
}

// Decidable reports whether a sequence is in the decidable set (the Csmith
// guard).  Exported so the corpus tests and any future consumer share ONE
// definition of "countable".
func Decidable(line string) bool { return decidable(line) }
