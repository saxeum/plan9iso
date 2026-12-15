package oracle

import (
	"os"
	"testing"

	"plan9iso/tools9/posixrc"
	"plan9iso/tools9/posixrc/internal/gencorpus"
)

// corpusSeeds seeds the read files f1.txt/f2.txt with the exact contents the
// generator's grammar assumes (it may only read these names).  Kept identical
// to tests/gediff.sh's staging and to the generator's readFiles comment.
func corpusSeeds() map[string]string {
	return map[string]string{
		"f1.txt": "bravo\nalpha\nx\n",
		"f2.txt": "alpha\none two three\n",
	}
}

// TestGeneratedGuestDifferential is the L7 measured corpus (#26): the
// hand-written corpora are a fixed sample; this one is seeded, random and
// DECIDABLE by construction (the Csmith rule -- see internal/gencorpus), so any
// divergence between host bash and the translated rc on the 9front guest is a
// real translator bug.
//
// Set GENCORPUS_N / GENCORPUS_SEEDS to widen; ORACLE_GUEST=0 skips.
func TestGeneratedGuestDifferential(t *testing.T) {
	if os.Getenv("ORACLE_GUEST") == "0" {
		t.Skip("ORACLE_GUEST=0")
	}
	g := guestRev9ctl(t)
	if !g.Available() {
		t.Skipf("guest channel not available (%s); skipping generated differential", g.Rev9ctl)
	}

	n := 40
	seeds := []int64{1, 2, 3, 5, 11, 42, 99}
	seedsEnv := os.Getenv("GENCORPUS_SEEDS")
	if seedsEnv != "" {
		// comma-separated
		var ss []int64
		cur := int64(0)
		seen := false
		for _, c := range seedsEnv {
			if c >= '0' && c <= '9' {
				cur = cur*10 + int64(c-'0')
				seen = true
			} else if c == ',' && seen {
				ss = append(ss, cur)
				cur, seen = 0, false
			}
		}
		if seen {
			ss = append(ss, cur)
		}
		if len(ss) > 0 {
			seeds = ss
		}
	}
	if v := os.Getenv("GENCORPUS_N"); v != "" {
		if k := atoi(v); k > 0 {
			n = k
		}
	}

	total, diverged := 0, 0
	for _, seed := range seeds {
		for _, sh := range gencorpus.Corpus(seed, n) {
			total++
			rcScript, err := posixrc.Translate(sh)
			if err != nil {
				// The grammar only emits the decidable closure, which D maps;
				// a refusal here would itself be a finding (grammar drift).
				t.Errorf("seed %d: D refused a generated (decidable) line %q: %v", seed, sh, err)
				continue
			}
			want, err := Run("bash", sh, corpusSeeds())
			if err != nil {
				t.Fatalf("bash run %q: %v", sh, err)
			}
			got, err := g.Run(rcScript, corpusSeeds())
			if err != nil {
				t.Fatalf("guest run of %q: %v", rcScript, err)
			}
			if (want.Status == 0) != (got.Status == 0) || want.Stdout != got.Stdout || FilesDiverge(want, got) {
				diverged++
				t.Errorf("DIVERGENCE (seed %d)\n bash: %q\n rc  : %q\n want: status=%d stdout=%q files=%v\n got : status=%d stdout=%q files=%v",
					seed, sh, rcScript, want.Status, want.Stdout, want.Files, got.Status, got.Stdout, got.Files)
			}
		}
	}
	t.Logf("generated differential: %d cases over %d seeds, %d diverged", total, len(seeds), diverged)
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return -1
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// TestGeneratedDifferential is the FAST generated corpus: same generator, same
// decidable set, but the rc side runs on host plan9port rc instead of the guest
// (mirroring TestDifferential vs TestGuestDifferential).  It is the version CI
// can run without a VM; the guest test is the authoritative one.
func TestGeneratedDifferential(t *testing.T) {
	rcPath := findRC(t)
	if rcPath == "" {
		t.Skip("no plan9port rc found (set RC=path); skipping generated host differential")
	}
	seeds := []int64{1, 2, 3, 5, 11, 42, 99}
	total, diverged := 0, 0
	for _, seed := range seeds {
		for _, sh := range gencorpus.Corpus(seed, 40) {
			total++
			rcScript, err := posixrc.Translate(sh)
			if err != nil {
				t.Errorf("seed %d: D refused a generated (decidable) line %q: %v", seed, sh, err)
				continue
			}
			want, err := Run("bash", sh, corpusSeeds())
			if err != nil {
				t.Fatalf("bash run %q: %v", sh, err)
			}
			got, err := Run(rcPath, rcScript, corpusSeeds())
			if err != nil {
				t.Fatalf("rc run of %q: %v", rcScript, err)
			}
			if (want.Status == 0) != (got.Status == 0) || want.Stdout != got.Stdout || FilesDiverge(want, got) {
				diverged++
				t.Errorf("DIVERGENCE (seed %d)\n bash: %q\n rc  : %q\n want: %+v\n got : %+v",
					seed, sh, rcScript, want, got)
			}
		}
	}
	t.Logf("generated host differential: %d cases over %d seeds, %d diverged", total, len(seeds), diverged)
}

// TestGeneratedDifferentialHasTeeth is the sensitivity check for the generated
// corpus: a deliberately corrupted translation of a generated case MUST be
// caught.  Without this, a green run could just mean the harness cannot fail.
func TestGeneratedDifferentialHasTeeth(t *testing.T) {
	rcPath := findRC(t)
	if rcPath == "" {
		t.Skip("no plan9port rc found; skipping")
	}
	// a generated case with a known-good translation whose transform CHANGES
	// the output (so dropping it is observable)
	sh := "echo alpha bravo | tr a-z A-Z"
	good, err := posixrc.Translate(sh)
	if err != nil {
		t.Fatalf("translate %q: %v", sh, err)
	}
	want, err := Run("bash", sh, corpusSeeds())
	if err != nil {
		t.Fatal(err)
	}
	goodRes, err := Run(rcPath, good, corpusSeeds())
	if err != nil {
		t.Fatal(err)
	}
	if (want.Status == 0) != (goodRes.Status == 0) || want.Stdout != goodRes.Stdout {
		t.Fatalf("faithful translation diverged (should not): want=%q got=%q", want.Stdout, goodRes.Stdout)
	}
	// a corrupted translation: drop the transform.  The harness must catch it.
	bad := "echo alpha bravo"
	badRes, err := Run(rcPath, bad, corpusSeeds())
	if err != nil {
		t.Fatal(err)
	}
	if want.Stdout == badRes.Stdout {
		t.Fatalf("corrupted translation produced the same output; the harness has no teeth")
	}
}
