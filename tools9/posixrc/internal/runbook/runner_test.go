package runbook

import (
	"os"
	"path/filepath"
	"testing"
)

// A binding that prints a fixed line; used to prove the runner EXECUTES and
// that the oracle verdict is applied by the caller, not invented.
func writeBinding(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRunnerExecutesBinding(t *testing.T) {
	dir := t.TempDir()
	p := writeBinding(t, dir, "linux.sh", "#!/bin/bash\necho hello-from-binding\n")
	rb := &Runbook{Task: "t", Oracle: GoalOracle}
	b := &Binding{Runbook: rb, OS: Linux, Path: p}
	r := &Runner{}
	rec, err := r.Run(b)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Origin != "runbook" {
		t.Fatalf("origin = %q, want runbook", rec.Origin)
	}
	if !contains(rec.Stdout, "hello-from-binding") {
		t.Fatalf("stdout = %q", rec.Stdout)
	}
}

// The runner does NOT decide: Pass is false until a Check* applies a verdict.
func TestRunnerDoesNotDecide(t *testing.T) {
	dir := t.TempDir()
	p := writeBinding(t, dir, "linux.sh", "#!/bin/bash\nexit 0\n")
	b := &Binding{Runbook: &Runbook{Task: "t", Oracle: GoalOracle}, OS: Linux, Path: p}
	rec, _ := (&Runner{}).Run(b)
	if rec.Pass {
		t.Fatal("runner must not set Pass; only the oracle decides")
	}
	CheckGoal(rec, true, "predicate satisfied")
	if !rec.Pass || rec.Detail != "predicate satisfied" {
		t.Fatalf("CheckGoal did not apply: %+v", rec)
	}
}

func TestCheckDifferential(t *testing.T) {
	want := &RunRecord{Status: 0, Stdout: "same\n"}
	got := &RunRecord{Status: 0, Stdout: "same\n"}
	CheckDifferential(want, got)
	if !got.Pass {
		t.Fatalf("identical results must pass: %s", got.Detail)
	}
	got2 := &RunRecord{Status: 1, Stdout: "diff\n"}
	CheckDifferential(want, got2)
	if got2.Pass {
		t.Fatal("divergent results must fail")
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
