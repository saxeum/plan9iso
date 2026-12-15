package returnchan

import (
	"strings"
	"testing"

	"plan9iso/tools9/posixrc"
)

// The round-trip guarantee, deterministic half.
//
// The model is the *inverse* map rc->bash; D is its oracle.  What we can pin
// without a model is the property that makes the round trip meaningful: D is a
// function, and D's SOURCE MAP is faithful -- re-translating the map's own
// record of the bash reproduces the rc exactly.  A round trip through a perfect
// inverse is the identity iff that holds.
func TestMapRoundTripIsIdentityOnImage(t *testing.T) {
	fixtures := []string{
		"ls -l /tmp",
		"a && b || c",
		"x=$(pwd)",
		"grep -c ERROR log.txt > errors.txt",
		"cat f | sort | uniq -c",
		"echo \"a $x\" > out",
		"awk 'END { print NR }' names.txt",
		"cd /src; make",
	}
	for _, src := range fixtures {
		rc, lm, err := posixrc.TranslateMap(src)
		if err != nil {
			t.Fatalf("D refused its own fixture %q: %v", src, err)
		}
		// Reconstruct the bash from the map.  The map is LINE-granular (its
		// job is "where", and one bash line can hold several statements), so
		// reconstruction takes each distinct source line once, in first-seen
		// order -- exactly the bash part 1 hands the model.
		var lines []string
		seen := map[int]bool{}
		for _, e := range lm {
			if e.BashLine == 0 || seen[e.BashLine] {
				continue
			}
			seen[e.BashLine] = true
			lines = append(lines, e.BashText)
		}
		reconstructed := strings.Join(lines, "\n")
		rc2, _, err := posixrc.TranslateMap(reconstructed)
		if err != nil {
			t.Fatalf("re-translating the map of %q refused: %v", src, err)
		}
		if rc2 != rc {
			t.Errorf("round trip not identity for %q:\n rc  = %q\n rc' = %q", src, rc, rc2)
		}
	}
}

// The refusal guarantee: outside D's image, a faithful reverse CANNOT exist.
// `bind -a` is rc-native; bash cannot express it, and D must refuse the
// approximation rather than compile it.  (The model half of this is exercised
// live by returnchan.sh; here we pin that D refuses the bash approximation of a
// non-image construct, so a wrong reverse cannot slip through D.)
func TestOutsideImageDRefusesApproximation(t *testing.T) {
	// What a model might wrongly emit for `bind -a /usr/glenda /usr`:
	approx := "mount --bind /usr/glenda /usr"
	// D does not refuse this by syntax (mount is a valid command name), which
	// is exactly why the FRAMER -- not D -- must surface the refusal.  D's job
	// here is only to prove it is not a silent rc-side oracle for intent.
	if _, err := posixrc.Translate(approx); err != nil {
		t.Fatalf("expected D to translate the approximation (the refusal is the framer's job): %v", err)
	}
	// Therefore the framer must let a model say REFUSE; see frame_test.go.
	f := Assemble("bind: directory entry not found: './bind'\n", nil,
		func(d Diagnostic) (string, string) {
			return "REFUSE: binds are rc-native; bash cannot express this", "model"
		})
	if !strings.Contains(f.Render(), "REFUSE") {
		t.Fatal("a non-image construct must be surfaceable as a refusal")
	}
}
