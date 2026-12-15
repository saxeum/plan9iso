// Command rctranslate is a drop-in for orchat's run_rc shell.
//
// orchat executes envOr("ORCHAT_RC", "rc") -c <cmd>; pointed at rctranslate,
// every command the model emits is (a) translated POSIX->rc, then (b) run by
// the real rc.  So a bash-thinking agent drives an idiomatic rc system with no
// orchat source change:
//
//	ORCHAT_RC=/tmp/rctranslate orchat ...
//
// The *translated* command is what runs.  Behaviour:
//
//	rctranslate -c 'ls -l 2>&1'   translate, then exec rc
//	rctranslate -translate-only -c ...   print the rc, don't run
//	rctranslate -show -c ...      print the rc to stderr, still run it
//
// Exit codes: 0 ok; the refuse code (3) if the input is outside the subset, in
// which case NOTHING is run and the reason is printed to stderr -- a loud
// failure, never a silent bad command.  With -show, refusals are reported but
// the original command is passed through unchanged (opt-in fallback).
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"plan9iso/tools9/posixrc"
)

func main() {
	var (
		cmdFlag = flag.String("c", "", "the command to translate and run")
		only    = flag.Bool("translate-only", false, "print the rc translation and exit")
		show    = flag.Bool("show", false, "print the translation to stderr")
		fallb   = flag.Bool("fallback", false, "on refusal, run the original command unchanged")
	)
	flag.Parse()

	cmd := *cmdFlag
	if cmd == "" && flag.NArg() > 0 {
		cmd = strings.Join(flag.Args(), " ")
	}
	if strings.TrimSpace(cmd) == "" {
		// no -c: read the command from stdin (one line), so callers can feed
		// it a file < /tmp/in and avoid every nested-quoting hazard.
		b, _ := io.ReadAll(os.Stdin)
		cmd = strings.TrimRight(string(b), "\n")
	}
	if strings.TrimSpace(cmd) == "" {
		fmt.Fprintln(os.Stderr, "rctranslate: empty command")
		os.Exit(2)
	}

	out, err := posixrc.Translate(cmd)
	if err != nil {
		var ref *posixrc.Refusal
		if ok, r := isRefusal(err); ok {
			ref = r
			fmt.Fprintf(os.Stderr, "rctranslate: %s\n", ref.Error())
			if *fallb {
				out = cmd // opt-in: run the original anyway
			} else {
				// refuse: run nothing, exit non-zero, loud
				os.Exit(3)
			}
		} else {
			fmt.Fprintf(os.Stderr, "rctranslate: %v\n", err)
			os.Exit(2)
		}
	}

	if *only {
		// clean: just the translation on stdout
		fmt.Println(out)
		return
	}
	if *show {
		fmt.Fprintf(os.Stderr, "[rctranslate] %s\n", out)
	}

	rc := os.Getenv("ORCHAT_REAL_RC")
	if rc == "" {
		rc = "rc"
	}
	c := exec.Command(rc, "-c", out)
	// Drop exported rc functions (fn#*) from the inherited env: rc re-reads
	// them and prints glaring syntax-error noise.  orchat already does this
	// for us, but be robust when run from an interactive/dirty shell.
	c.Env = cleanEnv()
	c.Stdin = os.Stdin
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	if err := c.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			os.Exit(ee.ExitCode())
		}
		fmt.Fprintf(os.Stderr, "rctranslate: rc: %v\n", err)
		os.Exit(1)
	}
}

func cleanEnv() []string {
	env := os.Environ()
	out := make([]string, 0, len(env))
	for _, kv := range env {
		if strings.HasPrefix(kv, "fn#") {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func isRefusal(err error) (bool, *posixrc.Refusal) {
	if r, ok := err.(*posixrc.Refusal); ok {
		return true, r
	}
	return false, nil
}
