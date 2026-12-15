// Command frame assembles the #31 return-channel frame: given the authored
// bash, D's source map, and the guest's rc output, it prints
//
//	where    -- the bash line behind each rc error (from the source map; exact)
//	means    -- a bash-shaped hypothesis (symbolic, or a model with -model)
//	verdict  -- never decided here; the goal oracle decides
//
// Usage:
//
//	posixrc -map < authored.bash 2> map.txt > prog.rc
//	frame -bash authored.bash -map map.txt -rc guest.out [-model]
//
// With -model it asks the guest orchat (rc->bash, the dense direction).  The
// model's answer is labelled a hypothesis and never becomes a verdict.
package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"plan9iso/tools9/posixrc/internal/returnchan"
)

func main() {
	bashFile := flag.String("bash", "", "authored bash file")
	mapFile := flag.String("map", "", "source map, 'map: rc:N bash:M TEXT' lines (posixrc -map)")
	rcFile := flag.String("rc", "", "file with the guest's combined rc output")
	useModel := flag.Bool("model", false, "ask the guest model for the reading (else symbolic)")
	rev9ctl := flag.String("rev9ctl", "", "path to rev9ctl (for -model)")
	ctlDir := flag.String("ctldir", "", "cwd for rev9ctl (the tools9 dir)")
	serveDir := flag.String("servedir", "", "dir served on :8099 for the model prompt")
	servePort := flag.String("serveport", "8099", "the :8099 port")
	flag.Parse()

	var bash []byte
	if *bashFile != "" {
		bash, _ = os.ReadFile(*bashFile)
	}
	rcOut := ""
	if *rcFile != "" {
		b, err := os.ReadFile(*rcFile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "read rc:", err)
			os.Exit(1)
		}
		rcOut = string(b)
	} else if stdin, _ := os.Stdin.Stat(); stdin != nil && stdin.Mode()&os.ModeCharDevice == 0 {
		b, _ := os.ReadFile("/dev/stdin")
		rcOut = string(b)
	}

	lineMap := map[int]returnchan.SourceRef{}
	if *mapFile != "" {
		b, err := os.ReadFile(*mapFile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "read map:", err)
			os.Exit(1)
		}
		lineMap = parseMap(string(b))
	}

	var readingOf func(returnchan.Diagnostic) (string, string)
	if *useModel {
		m := &returnchan.Model{
			Rev9ctl: *rev9ctl, CtlDir: *ctlDir,
			ServeDir: *serveDir, ServePort: *servePort,
		}
		readingOf = func(d returnchan.Diagnostic) (string, string) {
			got, err := m.Ask(string(bash), d.Raw)
			if err != nil || strings.TrimSpace(got) == "" {
				return "", "" // fall back to symbolic
			}
			return strings.Join(strings.Fields(got), " "), "model"
		}
	}

	f := returnchan.Assemble(rcOut, lineMap, readingOf)
	fmt.Print(f.Render())
}

// parseMap reads "map: rc:N bash:M TEXT" lines into {N: SourceRef{M, TEXT}}.
func parseMap(s string) map[int]returnchan.SourceRef {
	out := map[int]returnchan.SourceRef{}
	for _, ln := range strings.Split(s, "\n") {
		ln = strings.TrimSpace(ln)
		if !strings.HasPrefix(ln, "map:") {
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(ln, "map:"))
		// rc:N bash:M TEXT
		fields := strings.SplitN(rest, " ", 3)
		if len(fields) < 2 {
			continue
		}
		rc := num(strings.TrimPrefix(fields[0], "rc:"))
		bash := num(strings.TrimPrefix(fields[1], "bash:"))
		text := ""
		if len(fields) == 3 {
			text = fields[2]
		}
		if rc > 0 {
			out[rc] = returnchan.SourceRef{Line: bash, Text: text}
		}
	}
	return out
}

func num(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
