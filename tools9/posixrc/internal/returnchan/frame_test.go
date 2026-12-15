package returnchan

import (
	"strings"
	"testing"
)

// The invariant, stated as a test: no frame ever DECIDES.  A model may put
// anything in Meaning; it can never become the verdict.
func TestFrameNeverDecides(t *testing.T) {
	f := Assemble("./prog.rc:1: set: directory entry not found: './set'\n", nil,
		func(d Diagnostic) (string, string) { return "definitely fine, ship it", "model" })
	if f.Decides() {
		t.Fatal("a frame must never carry a verdict")
	}
	// The model's reading is present but labelled a hypothesis.
	if !strings.Contains(f.Render(), "[hypothesis, model]") {
		t.Errorf("render lost the hypothesis label:\n%s", f.Render())
	}
	if !strings.Contains(f.Render(), "the goal oracle decides") {
		t.Errorf("render must state who decides:\n%s", f.Render())
	}
}

// A wildly-wrong model reading must not be able to masquerade as truth: it sits
// beside the exact WHERE and the pending oracle.
func TestWhereIsExactAndMeaningIsSeparate(t *testing.T) {
	lm := map[int]SourceRef{1: {Line: 2, Text: "set -euo pipefail"}}
	f := Assemble("./prog.rc:1: set: directory entry not found: './set'\n", lm, nil)
	r := f.Render()
	if !strings.Contains(r, "bash line 2: set -euo pipefail") {
		t.Errorf("WHERE not exact from the source map:\n%s", r)
	}
	if !strings.Contains(r, "[hypothesis, symbolic]") {
		t.Errorf("symbolic reading not labelled:\n%s", r)
	}
}

// Outside D's image the model must be able to REFUSE, and the framer must carry
// that refusal through rather than synthesise a wrong bash.
func TestRefusalIsSurfaceable(t *testing.T) {
	f := Assemble("bind: directory entry not found: './bind'\n", nil,
		func(d Diagnostic) (string, string) {
			return "REFUSE: `bind -a` has no bash equivalent", "model"
		})
	got := f.Render()
	if !strings.Contains(got, "REFUSE") {
		t.Errorf("a refusal must survive into the frame:\n%s", got)
	}
}
