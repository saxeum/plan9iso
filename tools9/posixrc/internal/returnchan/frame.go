package returnchan

import (
	"strings"
)

// Frame is the assembled return-channel feedback for one round: the three parts
// kept visibly separate, so nothing fuzzy can masquerade as a verdict.
type Frame struct {
	Diagnostics []Diagnostic
	// Where is the exact part: rc line -> bash line, from D's source map.
	// It is populated by the caller (which holds the map); this type only
	// carries the per-diagnostic SourceRef.
	BashSoFar string // the authored bash, for the model's context
}

// Assemble builds a Frame: it parses rc output and attaches, to each
// diagnostic, the exact bash origin (via the source map) and a reading.
//
// readingOf: a function that returns a bash-shaped hypothesis for a diagnostic
// plus a provenance tag ("symbolic" or "model").  It may be nil, in which case
// the deterministic SymbolicMeaning is used.  The reading is stored as Meaning
// -- it is NEVER allowed to become a verdict; see Decides.
func Assemble(rcOut string, lineMap map[int]SourceRef, readingOf func(Diagnostic) (string, string)) Frame {
	diags := ParseError(rcOut)
	for i := range diags {
		d := &diags[i]
		if ref, ok := lineMap[d.Line]; ok {
			d.Where = ref
		} else if d.Command != "" {
			// No line number (a one-liner, or an unnumbered error): fall back
			// to a best-effort match on the source text -- still deterministic.
			d.Where = matchByText(d.Command, lineMap)
		}
		if readingOf != nil {
			d.Meaning, d.From = readingOf(*d)
		}
		if d.Meaning == "" {
			d.Meaning, d.From = SymbolicMeaning(*d), "symbolic"
		}
	}
	return Frame{Diagnostics: diags}
}

// matchByText finds the bash line mentioning the missing command, so an
// unnumbered error still points somewhere honest (or nowhere).
func matchByText(cmd string, lineMap map[int]SourceRef) SourceRef {
	best := SourceRef{}
	found := false
	for ln := 1; ln <= len(lineMap)+8; ln++ {
		ref, ok := lineMap[ln]
		if !ok || ref.Text == "" {
			continue
		}
		if strings.Contains(ref.Text, cmd) {
			if !found || ref.Line < best.Line {
				best, found = ref, true
			}
		}
	}
	return best
}

// Decides reports whether the frame may be treated as a *verdict*.  It never
// may: only the goal oracle decides.  Kept as an explicit, named function so
// the invariant is visible in the code and in tests.
func (f Frame) Decides() bool { return false }

// Render formats the frame for a human (or a prompt).  Note the labels: the
// "WHERE" is stated as fact, the "MEANS" as a hypothesis.
func (f Frame) Render() string {
	var b strings.Builder
	if len(f.Diagnostics) == 0 {
		b.WriteString("rc output contained no recognised error\n")
		return b.String()
	}
	for _, d := range f.Diagnostics {
		b.WriteString("rc said: " + d.Raw + "\n")
		if d.Where.Text != "" {
			b.WriteString("  where  : bash line " + itoa(d.Where.Line) + ": " + d.Where.Text + "\n")
		} else if d.Line > 0 {
			b.WriteString("  where  : rc line " + itoa(d.Line) + " (no bash origin in the map)\n")
		}
		if d.Kind.String() != "unknown" {
			b.WriteString("  kind   : " + d.Kind.String() + "\n")
		}
		if d.Meaning != "" {
			b.WriteString("  means  : " + d.Meaning + "   [hypothesis, " + d.From + "]\n")
		}
	}
	b.WriteString("  verdict: NOT decided here; the goal oracle decides\n")
	return b.String()
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
