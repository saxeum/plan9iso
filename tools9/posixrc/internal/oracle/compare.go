package oracle

// The oracle's verdict on a pair of results, split by the field that differs.
// Kept separate from the test so the mutation harness (level 5) can ask both
// "did the oracle catch this?" and "which field caught it?".

// Divergence records which observable fields differ between two Results.
// A zero Divergence means the oracle considers the two runs equivalent.
type Divergence struct {
	Status bool
	Stdout bool
	Stderr bool
	Files  bool // any file present on either side with differing (or missing) content
}

// Caught reports whether the oracle would flag this pair as divergent.
func (d Divergence) Caught() bool { return d.Status || d.Stdout || d.Stderr || d.Files }

// Any reports the first differing field name, for reporting.
func (d Divergence) Any() string {
	switch {
	case d.Status:
		return "status"
	case d.Stdout:
		return "stdout"
	case d.Stderr:
		return "stderr"
	case d.Files:
		return "files"
	}
	return "none"
}

// Compare is the oracle's judgement: the symmetric difference of the two runs.
//
// The file comparison is SYMMETRIC on purpose: every name present on either
// side is checked, so a file the rc run fails to create, or creates and bash
// did not, is a divergence.  (An earlier asymmetric version iterated only the
// bash side and was blind to exactly those two cases -- see mutation_test.go,
// TestOracleCatchesMissingAndExtraFiles.)
func Compare(want, got Result) Divergence {
	var d Divergence
	d.Status = want.Status != got.Status
	d.Stdout = want.Stdout != got.Stdout
	d.Stderr = want.Stderr != got.Stderr
	d.Files = FilesDiverge(want, got)
	return d
}

// FilesDiverge reports whether the two runs' touched files differ, SYMMETRICALLY:
// a name present on either side with different (or missing) content counts.  This
// is factored out so the guest oracle test can use the same rule -- it does not
// compare exit *status* the same way (the guest's rc reports status as text, not
// bash's integer), but the file rule must be identical or the two oracles would
// disagree about what counts as a divergence.
func FilesDiverge(want, got Result) bool {
	names := map[string]bool{}
	for n := range want.Files {
		names[n] = true
	}
	for n := range got.Files {
		names[n] = true
	}
	for n := range names {
		wf, wok := want.Files[n]
		gf, gok := got.Files[n]
		if !wok || !gok || wf != gf {
			return true
		}
	}
	return false
}
