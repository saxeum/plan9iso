package oracle

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Guest is a driver for running rc on the 9front guest through tools9/rev9ctl.
// It is the *authoritative* oracle (#26); the host plan9port rc is the fast one.
type Guest struct {
	Rev9ctl string // path to the rev9ctl binary
	CtlDir  string // cwd to run rev9ctl from (the tools9 dir)
}

// Available reports whether the guest channel answers.
func (g *Guest) Available() bool {
	if g.Rev9ctl == "" {
		return false
	}
	if _, err := os.Stat(g.Rev9ctl); err != nil {
		return false
	}
	out, err := g.run("echo alive")
	return err == nil && strings.Contains(out, "alive")
}

func (g *Guest) run(rcCmd string) (string, error) {
	c := exec.Command(g.Rev9ctl, rcCmd)
	c.Dir = g.CtlDir
	var out bytes.Buffer
	c.Stdout = &out
	c.Stderr = &out
	err := c.Run()
	return out.String(), err
}

// rcQuote single-quotes a string for rc (doubling embedded single quotes).
func rcQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// Run executes `rcScript` on the guest in a fresh sandbox seeded with files,
// and returns the same observable Result shape as the host oracle.
//
// The whole thing is one rc command so it crosses the channel atomically: set
// up the dir, seed files, run the script capturing status and combined output,
// then dump the touched files behind markers.  Markers are bare words, NOT
// "#..." -- '#' starts a comment in rc and would eat the whole line.
func (g *Guest) Run(rcScript string, seed map[string]string) (Result, error) {
	dir := "/tmp/posixrc-oracle"
	var b strings.Builder
	fmt.Fprintf(&b, "rm -rf %s; mkdir -p %s; cd %s; ", dir, dir, dir)
	for name, body := range seed {
		// rev9ctl carries ONE line to the guest, so multi-line seeds are
		// written with an append per line (after creating the file empty).
		fmt.Fprintf(&b, "echo -n '' > %s; ", rcQuote(name))
		for _, ln := range strings.Split(body, "\n") {
			fmt.Fprintf(&b, "echo %s >> %s; ", rcQuote(ln), rcQuote(name))
		}
	}
	b.WriteString("rcfile=rc.out; ")
	// join statements with ';' -- newlines would truncate at the channel
	script := strings.ReplaceAll(strings.TrimSpace(rcScript), "\n", "; ")
	fmt.Fprintf(&b, "{ %s } > $rcfile >[2=1]; ", script)
	b.WriteString("echo ORACLE-STATUS $status; ")
	b.WriteString("echo ORACLE-STDOUT; cat $rcfile; ")
	b.WriteString("echo ORACLE-FILES; ")
	b.WriteString("for (f in *) { if (! ~ $f rc.out) { echo ORACLE-FILE ^$f; cat $f } }; ")
	b.WriteString("echo ORACLE-END")

	out, err := g.run(b.String())
	if err != nil && !strings.Contains(out, "ORACLE-END") {
		return Result{}, fmt.Errorf("guest run failed: %v: %s", err, out)
	}
	return parseGuest(out)
}

// parseGuest parses the marker-delimited dump from Guest.Run.
func parseGuest(s string) (Result, error) {
	res := Result{Files: map[string]string{}}
	lines := strings.Split(s, "\n")
	i := 0
	// STATUS
	for i < len(lines) && !strings.HasPrefix(lines[i], "ORACLE-STATUS") {
		i++
	}
	if i < len(lines) {
		// rc's $status is a *string* (the wait message), null on success --
		// not a number like bash's $?.  Normalize to a bash-like exit code:
		// empty -> 0, anything else -> 1.
		st := strings.TrimSpace(strings.TrimPrefix(lines[i], "ORACLE-STATUS"))
		if st == "" {
			res.Status = 0
		} else {
			res.Status = 1
		}
		i++
	}
	// STDOUT
	for i < len(lines) && strings.TrimSpace(lines[i]) != "ORACLE-STDOUT" {
		i++
	}
	i++
	var so []string
	for i < len(lines) && strings.TrimSpace(lines[i]) != "ORACLE-FILES" {
		so = append(so, lines[i])
		i++
	}
	res.Stdout = norm(strings.Join(so, "\n"))
	// FILES: sequences of "##FILE name" + body
	i++ // past ##FILES
	for i < len(lines) {
		l := lines[i]
		if strings.TrimSpace(l) == "ORACLE-END" {
			break
		}
		if strings.HasPrefix(l, "ORACLE-FILE ") {
			name := strings.TrimPrefix(l, "ORACLE-FILE ")
			i++
			var body []string
			for i < len(lines) && !strings.HasPrefix(lines[i], "ORACLE-FILE ") && strings.TrimSpace(lines[i]) != "ORACLE-END" {
				body = append(body, lines[i])
				i++
			}
			if name == "rc.out" || name == "" {
				continue
			}
			res.Files[name] = norm(strings.Join(body, "\n"))
			continue
		}
		i++
	}
	return res, nil
}
