// Package returnchan is the RETURN CHANNEL of the POSIX->rc translator (#31).
//
// D (posixrc) is one-way: bash in, rc out.  The return channel closes the loop
// WITHOUT becoming a second translator.  It is a PIVOT: the model always reads
// rc and writes BASH (the dense direction), and D -- never the model -- writes
// the rc that actually runs.  So every applied command is D's output, valid by
// construction.
//
// The channel has three parts, and only one is a model:
//
//  1. WHERE   -- D's source map (bash line i <-> rc line j).  Exact, free.
//  2. WHAT IT MEANS -- a read of the rc error into a bash-shaped hypothesis.
//     A model may supply it; it is FUZZY and never trusted.
//  3. DID IT WORK  -- the goal oracle.  AUTHORITATIVE.
//
// Invariant (non-negotiable): TRANSLATION PROPOSES, THE ORACLE DECIDES.  The
// model's reading of an error is a correction HYPOTHESIS, never the verdict.
package returnchan

import (
	"regexp"
	"strconv"
	"strings"
)

// Kind classifies an rc error line.
type Kind int

const (
	KindUnknown  Kind = iota
	KindNotFound      // `<cmd>: directory entry not found: './cmd'`
	KindSyntax        // `token 'X': syntax error`
	KindNoMatch       // `grep N: no matches` (a pipeline stage failed)
	KindFailed        // generic non-zero exit with output
)

func (k Kind) String() string {
	switch k {
	case KindNotFound:
		return "not-found"
	case KindSyntax:
		return "syntax"
	case KindNoMatch:
		return "no-match"
	case KindFailed:
		return "failed"
	default:
		return "unknown"
	}
}

// Diagnostic is one interpreted line of rc output.
type Diagnostic struct {
	Raw     string // the original line, verbatim
	File    string // rc file named in the line, if any (e.g. "./prog.rc")
	Line    int    // 1-based rc line, 0 if the line carried none
	Command string // the offending command token, if identified
	Missing string // the path rc could not find (for KindNotFound)
	Kind    Kind

	// The three-part frame:
	Where   SourceRef // part 1: the bash origin, from D's source map (exact)
	Meaning string    // part 2: a bash-shaped reading (fuzzy; model or symbolic)
	From    string    // "symbolic" or "model" -- who supplied Meaning
}

// SourceRef is a back-reference into the authored bash.
type SourceRef struct {
	Line int
	Text string
}

var (
	// ./prog.rc:3: printf: directory entry not found: './printf'
	reNotFound = regexp.MustCompile(`^(?:(\S+):(\d+):\s*)?([^\s:]+):\s*directory entry not found:\s*'([^']*)'`)
	// ./prog.rc:1: token '=': syntax error
	reSyntax = regexp.MustCompile(`(?:(\S+?):(\d+):\s*)?token\s+'([^']*)':\s*syntax error`)
	// rc 3524: rc 3531: grep 3534: no matches
	reNoMatch = regexp.MustCompile(`(?:\S+\s+\d+:\s*)*(\S+)\s+\d+:\s*no matches`)
)

// ParseError reads combined rc output into structured diagnostics.  It is
// deterministic: it locates the offending token and (when the rc ran as a FILE,
// not a one-liner) the line, but it does not guess the CAUSE -- that is part 2.
func ParseError(rcOut string) []Diagnostic {
	var out []Diagnostic
	for _, ln := range strings.Split(rcOut, "\n") {
		raw := strings.TrimRight(ln, " \t\r")
		if strings.TrimSpace(raw) == "" {
			continue
		}
		d := Diagnostic{Raw: raw}
		if m := reNotFound.FindStringSubmatch(raw); m != nil {
			d.File, d.Line = m[1], atoi(m[2])
			d.Command, d.Missing, d.Kind = m[3], m[4], KindNotFound
		} else if m := reSyntax.FindStringSubmatch(raw); m != nil {
			d.File, d.Line = m[1], atoi(m[2])
			d.Command, d.Kind = m[3], KindSyntax
		} else if m := reNoMatch.FindStringSubmatch(raw); m != nil {
			d.Command, d.Kind = m[1], KindNoMatch
		} else if strings.Contains(raw, "directory entry not found") {
			d.Kind = KindNotFound
		} else {
			continue // not an error line we recognise; skip noise
		}
		out = append(out, d)
	}
	return out
}

func atoi(s string) int {
	if s == "" {
		return 0
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n
}

// knownAbsent is the set of names that are valid rc SYNTAX but name programs
// that do not exist on 9front.  Symbolic knowledge -- part 2's deterministic
// seed, and a check on any model reading.  Sources: 9front /bin listing and
// programs/README.md ("the guest also lacks printf, cut, head").
var knownAbsent = map[string]string{
	"printf":  "9front has no printf; use `echo` (echo always adds a newline)",
	"head":    "9front has no head; use `sed 3q` or `awk 'NR<=3'`",
	"cut":     "9front has no cut; use `awk` or `sed`",
	"dirname": "9front has no dirname; use `sed 's,/[^/]*$,,'`",
	"bash":    "9front has no bash; the shell is rc(1)",
	"sh":      "9front has no /bin/sh; the shell is rc(1)",
	"set":     "`set` is a bash builtin with no rc equivalent (rc has no shell options)",
	"read":    "bash's `read` is not Plan 9's `read` (a different program)",
	"tac":     "9front has no tac",
	"seq":     "9front has no seq; use `awk`",
}

// SymbolicMeaning is the deterministic part-2 reading: no model, just the known
// signatures and the known-absent tool table.  It is a starting hypothesis and
// a cross-check, never the verdict.
func SymbolicMeaning(d Diagnostic) string {
	switch d.Kind {
	case KindNotFound:
		name := base(d.Missing)
		if name == "" {
			name = base(d.Command)
		}
		if hint, ok := knownAbsent[name]; ok && hint != "" {
			return hint + " -- rewrite the authored bash to use it"
		}
		return "the program `" + name + "` does not exist on this system; " +
			"the authored bash names a tool 9front lacks"
	case KindSyntax:
		return "parse failed near `" + d.Command + "`; on 9front rc this is often " +
			"an unquoted `=` in a word (`echo a=b` -> `echo 'a=b'`)"
	case KindNoMatch:
		return "`" + d.Command + "` exited non-zero (no matches); in bash this is " +
			"often the intended 'empty result' case -- guard it, do not treat it as an error"
	default:
		return "rc reported a failure; read it in bash terms and propose a correction"
	}
}

func base(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[i+1:]
	}
	return p
}
