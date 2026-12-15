package coverage

import (
	"fmt"
	"sort"
	"strings"
)

// Markdown renders the coverage table as COVERAGE.md.  The README is generated
// from the same Table the test checks, so the human view and the machine check
// cannot drift: regenerate after changing the table.
func Markdown() (string, error) {
	uni, err := UniverseList()
	if err != nil {
		return "", err
	}
	ver, _ := ModuleVersion()

	var b strings.Builder
	b.WriteString("# POSIX->rc translator: node coverage\n\n")
	fmt.Fprintf(&b, "The soundness boundary of the translator, stated as a map over\n")
	fmt.Fprintf(&b, "`mvdan.cc/sh/v3@%s` syntax node types.\n\n", ver)
	b.WriteString("Every node type the parser can produce is classified **mapped**,\n")
	b.WriteString("**refused**, or **not-applicable**, with a witnessing input for the\n")
	b.WriteString("first two.  `coverage_test.go` walks this table and fails if a node\n")
	b.WriteString("type is unclassified, if a table entry is stale, or if a witness does\n")
	b.WriteString("not do what its class says.  When it passes, \"the translator is done\"\n")
	b.WriteString("is a finite claim -- unlike a fuzz corpus, which never terminates.\n\n")
	fmt.Fprintf(&b, "Discovered node types: **%d**.  Classified: **%d**.\n\n", len(uni), len(Table))

	byClass := map[Class][]Entry{}
	for _, e := range Table {
		byClass[e.Class] = append(byClass[e.Class], e)
	}
	for _, c := range []Class{Mapped, Refused, NotApplicable} {
		es := byClass[c]
		sort.Slice(es, func(i, j int) bool { return es[i].Node < es[j].Node })
		fmt.Fprintf(&b, "## %s (%d)\n\n", title(c), len(es))
		switch c {
		case Mapped:
			b.WriteString("| node | witness | note |\n|------|---------|------|\n")
		case Refused:
			b.WriteString("| node | witness | refusal |\n|------|---------|---------|\n")
		default:
			b.WriteString("| node | why no decision |\n|------|------------------|\n")
		}
		for _, e := range es {
			switch c {
			case NotApplicable:
				fmt.Fprintf(&b, "| `%s` | %s |\n", e.Node, e.Note)
			default:
				fmt.Fprintf(&b, "| `%s` | `%s` | %s |\n", e.Node, esc(e.Witness), e.Note)
			}
		}
		b.WriteString("\n")
	}
	return b.String(), nil
}

func title(c Class) string {
	switch c {
	case Mapped:
		return "Mapped"
	case Refused:
		return "Refused"
	default:
		return "Not applicable"
	}
}

func esc(s string) string {
	return strings.ReplaceAll(s, "|", "\\|")
}
