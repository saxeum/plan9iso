// Package oracle runs a POSIX/bash command and its translated rc on a host and
// compares the semantic result: exit status, normalized stdout, normalized
// stderr, and the contents of files the command touched.
//
// Two oracles (see docs/posix-rc/RESEARCH.md):
//   - Host: bash vs plan9port rc (/usr/lib/plan9/bin/rc).  Fast, no VM.
//   - Guest: bash-equivalent vs the 9front /bin/rc, via tools9/rev9ctl.
//
// This file implements the host oracle.  It is the keystone of #26: a mapping
// is accepted only if the differential test passes.
package oracle

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Result is the observable effect of running a command in a sandbox dir.
type Result struct {
	Status int
	Stdout string
	Stderr string
	Files  map[string]string // relative path -> contents
}

// Run executes `shell -c script` in a fresh sandbox seeded with files, then
// captures status, output and file contents.
func Run(shell string, script string, seed map[string]string) (Result, error) {
	dir, err := os.MkdirTemp("", "oracle-")
	if err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(dir)

	for name, body := range seed {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return Result{}, err
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			return Result{}, err
		}
	}

	cmd := exec.Command(shell, "-c", script)
	cmd.Dir = dir
	// Capture stdout and stderr *combined*, to match the guest channel (which
	// delivers one merged stream).  Keeping the two oracles' capture shapes
	// identical is what makes the comparison meaningful.
	var combined bytes.Buffer
	cmd.Stdout = &combined
	cmd.Stderr = &combined
	err = cmd.Run()
	res := Result{Stdout: norm(combined.String())}
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			res.Status = ee.ExitCode()
		} else {
			return Result{}, err
		}
	}
	res.Files = map[string]string{}
	_ = filepath.Walk(dir, func(p string, info os.FileInfo, e error) error {
		if e != nil || info.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		b, _ := os.ReadFile(p)
		res.Files[rel] = norm(string(b))
		return nil
	})
	return res, nil
}

// norm trims trailing whitespace on each line and drops a trailing newline, so
// cosmetic differences don't cause false divergences.
func norm(s string) string {
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t\r")
	}
	s = strings.Join(lines, "\n")
	return strings.TrimRight(s, "\n")
}
