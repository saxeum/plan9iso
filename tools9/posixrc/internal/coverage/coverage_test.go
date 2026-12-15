package coverage

import (
	"testing"

	"plan9iso/tools9/posixrc"
)

// TestEveryNodeClassified is the falsifiability check.  It fails if:
//
//   - the derived node-type universe contains a type the table does not
//     classify (a new construct appeared and nobody decided how to treat it);
//   - the table classifies a type the library does not have (a stale entry);
//   - a mapped entry with no witness, or a witness that is REFUSED;
//   - a refused entry with no witness, or a witness that TRANSLATES (i.e. it
//     is not actually refused -- the classification lies).
//
// When this passes, "the fiber is done" is a finite claim: every node type the
// parser can produce is mapped-or-refused with a witness.  Unlike a fuzz corpus,
// it terminates.
func TestEveryNodeClassified(t *testing.T) {
	universe, err := Universe()
	if err != nil {
		t.Fatalf("cannot derive node universe: %v", err)
	}
	if len(universe) == 0 {
		t.Fatal("empty node universe -- the scan failed silently")
	}

	classified := map[string]Entry{}
	for _, e := range Table {
		if _, dup := classified[e.Node]; dup {
			t.Errorf("duplicate classification for %s", e.Node)
		}
		classified[e.Node] = e
	}

	for node := range universe {
		if _, ok := classified[node]; !ok {
			t.Errorf("UNCLASSIFIED node type %s: add it to coverage.Table "+
				"(mapped | refused | n/a) with a witness", node)
		}
	}
	for node := range classified {
		if !universe[node] {
			t.Errorf("stale table entry %s: not a node type in this library version", node)
		}
	}
}

// TestWitnessesAreHonest executes every witness and checks it does what its
// classification says.
func TestWitnessesAreHonest(t *testing.T) {
	for _, e := range Table {
		e := e
		if e.Witness == "" {
			if e.Class != NotApplicable {
				t.Errorf("%s: class %s needs a witness", e.Node, e.Class)
			}
			continue
		}
		_, err := posixrc.Translate(e.Witness)
		refused := err != nil
		switch e.Class {
		case Mapped:
			if refused {
				t.Errorf("%s: classified mapped but witness %q is refused: %v",
					e.Node, e.Witness, err)
			}
		case Refused:
			if !refused {
				t.Errorf("%s: classified refused but witness %q translates cleanly",
					e.Node, e.Witness)
			}
		case NotApplicable:
			// A witness is optional here; if present it may go either way.
		}
	}
}

// TestWitnessesReachTheirNode proves each witness actually causes the parser to
// emit the node type it vouches for -- otherwise the table could "classify" a
// construct with an input that never exercises it.
func TestWitnessesReachTheirNode(t *testing.T) {
	for _, e := range Table {
		if e.Witness == "" || e.Class == NotApplicable {
			continue
		}
		got, err := nodesIn(e.Witness)
		if err != nil {
			t.Errorf("%s: witness %q does not parse: %v", e.Node, e.Witness, err)
			continue
		}
		if !got[e.Node] {
			t.Errorf("%s: witness %q does not produce that node (got %v)",
				e.Node, e.Witness, keys(got))
		}
	}
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
