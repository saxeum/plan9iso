package main

import (
	"strings"
	"testing"

	"plan9iso/tools9/posixrc"
)

// A script piped on stdin must be read WHOLE, not truncated to its first line.
// The old stdin path used a single bufio.Scanner.Scan(), so everything after
// the first statement vanished silently -- the precise failure this tool exists
// to prevent.  Pin the whole-read behaviour.
func TestReadInputReadsAllOfStdin(t *testing.T) {
	const script = "a=$(x)\nb=$(y)\nc=$(z)\n"
	got, err := readInput(nil, strings.NewReader(script))
	if err != nil {
		t.Fatalf("readInput: %v", err)
	}
	if got != script {
		t.Fatalf("readInput truncated stdin:\n got %q\nwant %q", got, script)
	}
}

// With args, stdin is ignored and the joined argv is used (the documented
// one-liner form).
func TestReadInputPrefersArgs(t *testing.T) {
	got, err := readInput([]string{"ls", "-l"}, strings.NewReader("ignored"))
	if err != nil {
		t.Fatalf("readInput: %v", err)
	}
	if got != "ls -l" {
		t.Fatalf("readInput(args) = %q, want %q", got, "ls -l")
	}
}

// The whole-script path must translate a multi-statement file, not just the
// first line: two assignments become two rc statements.
func TestWholeScriptTranslatesEveryStatement(t *testing.T) {
	src, err := readInput(nil, strings.NewReader("a=$(x)\nb=$(y)\n"))
	if err != nil {
		t.Fatal(err)
	}
	out, err := posixrc.Translate(src)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	want := "a=`{x}\nb=`{y}"
	if strings.TrimSpace(out) != want {
		t.Fatalf("translate(whole script):\n got %q\nwant %q", out, want)
	}
}
