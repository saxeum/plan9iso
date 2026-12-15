package runbook

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// buildLib makes a temp library with one well-formed runbook plus the files the
// tests need.  Kept explicit so each test states its own tree.
func buildLib(t *testing.T, skeleton string, files ...string) *Library {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "demo_task")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "skeleton.md"), []byte(skeleton), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("#!/bin/sh\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	lib, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	return lib
}

const goodSkeleton = `task: demo_task
summary: a demonstration task
oracle: goal
predicate: out.txt contains ok
tier: 1

Prose body for humans.
`

func TestParseSkeletonGood(t *testing.T) {
	rb, err := parseSkeletonText(goodSkeleton, "/x")
	if err != nil {
		t.Fatal(err)
	}
	if rb.Task != "demo_task" || rb.Oracle != GoalOracle || rb.Tier != 1 {
		t.Fatalf("unexpected: %+v", rb)
	}
	if rb.Predicate == "" || rb.Summary == "" {
		t.Fatalf("missing fields: %+v", rb)
	}
}

func TestParseSkeletonRejectsMalformed(t *testing.T) {
	cases := map[string]string{
		"no oracle":    "task: t\nsummary: s\npredicate: p\n",
		"bad oracle":   "task: t\nsummary: s\npredicate: p\noracle: maybe\n",
		"no predicate": "task: t\nsummary: s\noracle: goal\n",
		"no task":      "summary: s\noracle: goal\npredicate: p\n",
		"bad tier":     "task: t\nsummary: s\noracle: goal\npredicate: p\ntier: x\n",
	}
	for name, skel := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := parseSkeletonText(skel, "/x"); err == nil {
				t.Fatalf("expected error for %s", name)
			}
		})
	}
}

// TestDispatchSelectsBinding: D0 returns the native binding for the OS.
func TestDispatchSelectsBinding(t *testing.T) {
	lib := buildLib(t, goodSkeleton, "linux.sh", "plan9.sh")
	b, err := lib.Dispatch("demo_task", Plan9)
	if err != nil {
		t.Fatal(err)
	}
	if b.OS != Plan9 || filepath.Base(b.Path) != "plan9.sh" {
		t.Fatalf("wrong binding: %+v", b)
	}
	b, err = lib.Dispatch("demo_task", Linux)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(b.Path) != "linux.sh" {
		t.Fatalf("wrong binding: %+v", b)
	}
}

// TestDispatchExit4: an unknown task is a DispatchError with exit code 4 --
// DISTINCT from D1's exit 3.  This is the load-bearing distinction of #30.
func TestDispatchExit4(t *testing.T) {
	lib := buildLib(t, goodSkeleton, "linux.sh", "plan9.sh")
	_, err := lib.Dispatch("no_such_task", Plan9)
	if err == nil {
		t.Fatal("expected a dispatch refusal")
	}
	var de *DispatchError
	if !errors.As(err, &de) {
		t.Fatalf("want *DispatchError, got %T: %v", err, err)
	}
	if de.ExitCode() != 4 {
		t.Fatalf("dispatch refusal must exit 4, got %d", de.ExitCode())
	}
	if len(de.Known) != 1 || de.Known[0] != "demo_task" {
		t.Fatalf("refusal must list the covered set: %+v", de.Known)
	}
}

// TestDispatchMissingBindingIsExit4: a runbook without a binding for the OS is
// also an exit-4 refusal (not a crash, not a silent pass).
func TestDispatchMissingBindingIsExit4(t *testing.T) {
	lib := buildLib(t, goodSkeleton, "linux.sh") // no plan9.sh
	_, err := lib.Dispatch("demo_task", Plan9)
	var de *DispatchError
	if !errors.As(err, &de) || de.ExitCode() != 4 {
		t.Fatalf("want exit-4 DispatchError, got %v", err)
	}
}

// TestFrontier: the coverage axis reports tasks with no runbook.
func TestFrontier(t *testing.T) {
	lib := buildLib(t, goodSkeleton, "linux.sh", "plan9.sh")
	got := lib.Frontier([]string{"demo_task", "other_task", "third"})
	want := []string{"other_task", "third"}
	if len(got) != len(want) {
		t.Fatalf("frontier = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("frontier = %v, want %v", got, want)
		}
	}
}

// TestLoadIsStrict: a malformed skeleton anywhere fails the whole load, so a
// broken runbook cannot silently shrink coverage.
func TestLoadIsStrict(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "bad")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "skeleton.md"), []byte("task: bad\nsummary: s\n"), 0o644)
	if _, err := Load(root); err == nil {
		t.Fatal("expected Load to reject a skeleton with no oracle/predicate")
	}
}
