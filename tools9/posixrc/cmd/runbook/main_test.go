package main

import (
	"os"
	"path/filepath"
	"testing"
)

// writeLib makes a tiny runbooks tree and points $RUNBOOKS at it, returning a
// restore func.  One runbook, one known task.
func writeLib(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "skeleton.md"), []byte(
		"task: demo\nsummary: s\noracle: goal\npredicate: p\ntier: 1\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "linux.sh"), []byte("#!/bin/sh\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "plan9.sh"), []byte("#!/bin/rc\n"), 0o644)
	t.Setenv("RUNBOOKS", root)
}

// TestDispatchExit4 pins the load-bearing distinction of #30: D0's refusal is
// exit 4, distinct from D1's exit 3.
func TestDispatchExit4(t *testing.T) {
	writeLib(t)
	if code := run([]string{"dispatch", "demo", "plan9"}); code != 0 {
		t.Fatalf("known task: want exit 0, got %d", code)
	}
	if code := run([]string{"dispatch", "nope", "plan9"}); code != 4 {
		t.Fatalf("unknown task: want exit 4 (D0 refusal), got %d", code)
	}
}

// TestMalformedLibraryIsNotExit4: a broken library is a library error (exit 2),
// never confused with a dispatch miss.
func TestMalformedLibraryIsNotExit4(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "bad")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "skeleton.md"), []byte("task: bad\n"), 0o644)
	t.Setenv("RUNBOOKS", root)
	if code := run([]string{"dispatch", "bad", "plan9"}); code != 2 {
		t.Fatalf("malformed library: want exit 2, got %d", code)
	}
}
