package gencorpus

import (
	"math/rand"
	"testing"
)

// TestDecidableAcceptsGenerated: every line the generator emits is inside the
// decidable set by construction -- the harness must never see a line the guard
// would exclude.  This is the Csmith contract's first half.
func TestDecidableAcceptsGenerated(t *testing.T) {
	for seed := int64(1); seed <= 40; seed++ {
		g := &gen{r: rand.New(rand.NewSource(seed)), maxDepth: 3}
		for i := 0; i < 200; i++ {
			line := g.sequence()
			if line == "" {
				continue
			}
			if !decidable(line) {
				t.Fatalf("seed %d: generator emitted a non-decidable line: %q", seed, line)
			}
		}
	}
}

// TestDecidableExcludesUndecidable: the guard's second half.  These shapes are
// exactly the ones whose bash<->rc equivalence is NOT decidable (or which name
// programs/paths outside the vocabulary), so they must be EXCLUDED, never
// counted as bugs.
func TestDecidableExcludesUndecidable(t *testing.T) {
	bad := []string{
		// wc: 9front pads counts ("      4"), GNU does not ("4"), and the
		// oracle trims only trailing whitespace -- so wc output is not
		// byte-equivalent and is undecidable under the Csmith rule.
		"seq 6 | wc -c",
		"cat f1.txt | wc -l",
		"echo hi | wc -w",
		"seq 6 | wc -c | wc -c",
		"cat f1.txt | wc -l | sed -n 3p",
		// tools outside the modelled vocabulary (locale/ordering/format differ)
		"ls -l",
		"date",
		"ps aux",
		"awk '{print $1}'",
		// programs absent on 9front entirely (names, not forms -- the L6 finding)
		"printf 'x\\n'",
		"head -n 1",
		"cut -d, -f1",
		// shell constructs the boundary refuses or that are not in the closure
		"if true; then echo x; fi",
		"for i in a b; do echo $i; done",
		"echo $((1+2))",
		// abreals: bare operands, unrecognised quoted bodies
		"cat nope.txt",
		"echo \"x\"; rm f1.txt",
		"",
	}
	for _, line := range bad {
		if decidable(line) {
			t.Errorf("guard accepted an undecidable line: %q", line)
		}
	}
}

// TestSeedsReproducible: the corpus is seeded, so the same seed yields the same
// lines -- a differential run must be reproducible.
func TestSeedsReproducible(t *testing.T) {
	emit := func(seed int64, n int) []string {
		g := &gen{r: rand.New(rand.NewSource(seed)), maxDepth: 3}
		var out []string
		for len(out) < n {
			if s := g.sequence(); s != "" && decidable(s) {
				out = append(out, s)
			}
		}
		return out
	}
	a := emit(11, 50)
	b := emit(11, 50)
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("seed 11 not reproducible at %d: %q vs %q", i, a[i], b[i])
		}
	}
}
