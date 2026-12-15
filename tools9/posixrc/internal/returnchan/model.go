package returnchan

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Model is the FUZZY part-2 reader: it turns an rc error into a bash-shaped
// hypothesis by asking a model that reads rc and writes BASH (the dense
// direction).  It must never write rc, and its output is inert until the goal
// oracle agrees.
//
// The model runs in the guest as orchat, fed through the same :8099 server the
// rest of the harness uses (a multi-line prompt cannot cross rev9ctl, which
// carries one line).
type Model struct {
	// Rev9ctl drives the guest; CtlDir is the tools9 dir to run it from.
	Rev9ctl string
	CtlDir  string
	// ServeDir/ServePort stage the prompt file for the guest's `hget`.
	ServeDir  string
	ServePort string
	// System pins the DENSE direction; Rounds bounds the turn.
	System string
	Rounds int
}

// DefaultSystem demands the dense direction and forbids writing rc, so the
// model can never step outside its competence (and D keeps sole authorship of
// the rc that runs).
const DefaultSystem = "You read Plan 9 rc(1) and write POSIX bash. " +
	"You are given bash a user wrote, and the rc(1) error that bash produced " +
	"after being translated to rc. Explain, in bash terms ONLY, what is wrong " +
	"with the bash and what to change. NEVER write rc; the translator owns rc. " +
	"If the construct cannot be expressed in bash at all, say REFUSE and why. " +
	"Answer in at most 4 lines."

// Ask sends the (bash, rc-error) pair to the guest model and returns its
// bash-shaped reading.  Any error is returned so the caller can fall back to
// the symbolic reading -- the model is optional, never load-bearing.
func (m *Model) Ask(authoredBash, rcError string) (string, error) {
	if m.Rev9ctl == "" {
		return "", fmt.Errorf("no model configured")
	}
	if _, err := os.Stat(m.Rev9ctl); err != nil {
		return "", err
	}
	if m.ServeDir == "" || m.ServePort == "" {
		return "", fmt.Errorf("no serve dir/port for the prompt")
	}
	rounds := m.Rounds
	if rounds == 0 {
		rounds = 4
	}
	sys := m.System
	if sys == "" {
		sys = DefaultSystem
	}
	prompt := "BASH THE USER WROTE:\n" + authoredBash +
		"\n\nRC ERROR AFTER TRANSLATION:\n" + rcError +
		"\n\nWhat is wrong with the bash, in bash terms? (never write rc)\n"

	name := "returnchan.prompt.txt"
	if err := os.WriteFile(filepath.Join(m.ServeDir, name), []byte(prompt), 0o644); err != nil {
		return "", fmt.Errorf("stage prompt: %w", err)
	}
	// System prompt must be one rc word: single-quote it.
	s := "'" + strings.ReplaceAll(sys, "'", "''") + "'"
	// Stage the prompt inside the guest, then pipe it to orchat.  Break the
	// rc into one line with ';' so it crosses rev9ctl intact.
	gdir := "/tmp/returnchan"
	url := fmt.Sprintf("http://10.0.2.2:%s/%s", m.ServePort, name)
	rc := fmt.Sprintf(
		". $home/lib/private/env; mkdir -p %s; hget %s > %s/prompt.txt; "+
			"cd %s; cat prompt.txt | /usr/glenda/soper/gofun/orchat -system %s -rounds %d -noreasoning -noexec",
		gdir, url, gdir, gdir, s, rounds)
	c := exec.Command(m.Rev9ctl, rc)
	c.Dir = m.CtlDir
	var out bytes.Buffer
	c.Stdout = &out
	c.Stderr = &out
	if err := c.Run(); err != nil && out.Len() == 0 {
		return "", err
	}
	return strings.TrimSpace(out.String()), nil
}
