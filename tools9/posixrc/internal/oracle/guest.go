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
		// rev9ctl carries ONE line to the guest and the guest has no `printf`,
		// so a seed is written line by line.  `echo` ALWAYS adds a newline, so
		// reproducing a body exactly takes care at the end:
		//   - split on "\n"; a trailing "" means the body ended in a newline;
		//   - echo every interior line normally (each adds its "\n");
		//   - the final line, if the body did NOT end in a newline, must be
		//     written with `echo -n` (verified to suppress the newline on
		//     9front) or the file gains a newline the host oracle's does not.
		// Both a spurious trailing blank line and a missing-newline seed were
		// found by the symmetric file check in level 5.
		fmt.Fprintf(&b, "echo -n '' > %s; ", rcQuote(name))
		lines := strings.Split(body, "\n")
		endsNL := len(lines) > 1 && lines[len(lines)-1] == ""
		if endsNL {
			lines = lines[:len(lines)-1]
		}
		for i, ln := range lines {
			lastNoNL := i == len(lines)-1 && !endsNL
			flag := ""
			if lastNoNL {
				flag = "-n "
			}
			fmt.Fprintf(&b, "echo %s%s >> %s; ", flag, rcQuote(ln), rcQuote(name))
		}
	}
	b.WriteString("rcfile=rc.out; ")
	// join statements with ';' -- newlines would truncate at the channel
	script := strings.ReplaceAll(strings.TrimSpace(rcScript), "\n", "; ")
	fmt.Fprintf(&b, "{ %s } > $rcfile >[2=1]; ", script)
	b.WriteString("echo ORACLE-STATUS $status; ")
	b.WriteString("echo ORACLE-STDOUT; cat $rcfile; ")
	b.WriteString("echo ORACLE-FILES; ")
	// Note the explicit space: `echo ORACLE-FILE ^$f` in rc concatenates with
	// NO separator (^ is bare juxtaposition), yielding "ORACLE-FILEout.txt" and
	// defeating the parser's "ORACLE-FILE " prefix. The space must be inside
	// the quotes: 'ORACLE-FILE '^$f.
	// Each file is bracketed by explicit markers on their own lines, so a body
	// with NO trailing newline (whose `cat` would otherwise run straight into
	// the next marker, e.g. `"a"ORACLE-END`) is still parseable.
	b.WriteString("for (f in *) { if (! ~ $f rc.out) { echo 'ORACLE-FILE '^$f; echo ORACLE-BODY; cat $f; echo ORACLE-ENDBODY } }; ")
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
			for i < len(lines) && strings.TrimSpace(lines[i]) != "ORACLE-BODY" {
				i++
			}
			i++ // past ORACLE-BODY
			// The body may end without a newline, in which case `cat`'s last
			// line glues to the marker: "appleORACLE-ENDBODY". Split the marker
			// off the final line.
			var body []string
			for i < len(lines) {
				ln := lines[i]
				if idx := strings.Index(ln, "ORACLE-ENDBODY"); idx >= 0 {
					if pre := ln[:idx]; pre != "" {
						body = append(body, pre)
					}
					break
				}
				body = append(body, ln)
				i++
			}
			i++ // past ORACLE-ENDBODY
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
