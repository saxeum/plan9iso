// Command runbook is D0, the BASE-layer dispatcher (#30): it maps a task to a
// native binding, or refuses with EXIT 4.
//
//	exit 0  dispatched: the binding path (and oracle kind) is printed
//	exit 4  no runbook for this task, or no binding for this OS  (D0 refusal)
//	exit 1  usage
//	exit 2  the library is malformed (a broken runbook, not a miss)
//
// Exit 4 is deliberately distinct from the translator's exit 3
// (cmd/posixrc: "no translation for this construct").  D0's refusal means a
// different fallback: the model proposes a plan (base-unsafe), where exit 3
// only sends it back to another translation (base still safe).  See
// internal/runbook for why that distinction is load-bearing.
//
//	runbook dispatch <task> [linux|plan9]
//	runbook list
//	runbook frontier <task> [task...]
//
// The library root defaults to $RUNBOOKS, else ./runbooks relative to the repo.
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"plan9iso/tools9/posixrc/internal/oracle"
	"plan9iso/tools9/posixrc/internal/runbook"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		usage()
		return 1
	}
	root, err := libraryRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, "runbook:", err)
		return 2
	}
	lib, err := runbook.Load(root)
	if err != nil {
		// A malformed library is not a dispatch miss: exit 2, not 4.
		fmt.Fprintln(os.Stderr, "runbook: library:", err)
		return 2
	}

	switch args[0] {
	case "dispatch":
		if len(args) < 2 {
			usage()
			return 1
		}
		target := runbook.Plan9
		if len(args) >= 3 {
			switch args[2] {
			case "linux":
				target = runbook.Linux
			case "plan9":
				target = runbook.Plan9
			default:
				fmt.Fprintf(os.Stderr, "runbook: unknown OS %q (want linux|plan9)\n", args[2])
				return 1
			}
		}
		b, err := lib.Dispatch(args[1], target)
		if err != nil {
			var de *runbook.DispatchError
			if errors.As(err, &de) {
				fmt.Fprintln(os.Stderr, de.Error())
				if len(de.Known) > 0 {
					fmt.Fprintln(os.Stderr, "covered tasks:", join(de.Known))
				}
				return de.ExitCode() // 4
			}
			fmt.Fprintln(os.Stderr, "runbook:", err)
			return 2
		}
		// Print machine-readable: path, oracle kind, task.
		fmt.Printf("binding=%s\noracle=%s\ntask=%s\n", b.Path, b.Runbook.Oracle, b.Runbook.Task)
		return 0
	case "list":
		for _, rb := range lib.All() {
			fmt.Printf("%-24s tier=%d oracle=%-12s %s\n", rb.Task, rb.Tier, rb.Oracle, rb.Summary)
		}
		return 0
	case "check":
		return checkLibrary(lib)
	case "run":
		return runBinding(root, args[1:])
	case "frontier":
		if len(args) < 2 {
			usage()
			return 1
		}
		f := lib.Frontier(args[1:])
		if len(f) == 0 {
			fmt.Println("(all tasks covered)")
			return 0
		}
		for _, t := range f {
			fmt.Println(t)
		}
		// The frontier is the base-unsafe set; its size is nonzero by design
		// until the library covers the task.
		return 0
	default:
		usage()
		return 1
	}
}

// checkLibrary verifies the runbook TREE, not a run: every runbook has a
// skeleton with a declared oracle, both native bindings, and >=1 case.  This is
// #30's structural acceptance criterion, made mechanical (rule 1: one skeleton,
// N bindings; rule 5: a case per counterexample).
func checkLibrary(lib *runbook.Library) int {
	bad := 0
	for _, rb := range lib.All() {
		problems := []string{}
		if rb.Oracle != runbook.GoalOracle && rb.Oracle != runbook.DifferentialOracle {
			problems = append(problems, "no declared oracle")
		}
		if !rb.HasBinding(runbook.Linux) {
			problems = append(problems, "no linux binding")
		}
		if !rb.HasBinding(runbook.Plan9) {
			problems = append(problems, "no plan9 binding")
		}
		cases, _ := filepath.Glob(filepath.Join(rb.Dir, "cases", "*.case"))
		if len(cases) == 0 {
			problems = append(problems, "no cases")
		}
		if len(problems) > 0 {
			fmt.Printf("FAIL %-24s %s\n", rb.Task, join(problems))
			bad++
			continue
		}
		fmt.Printf("ok   %-24s tier=%d oracle=%-12s cases=%d\n", rb.Task, rb.Tier, rb.Oracle, len(cases))
	}
	// #30 requires at least one Tier-3 runbook (the shape carries base-
	// divergent tasks).
	haveT3 := false
	for _, rb := range lib.All() {
		if rb.Tier == 3 {
			haveT3 = true
		}
	}
	if !haveT3 {
		fmt.Println("FAIL no tier-3 runbook (the base-divergent shape is unproven)")
		bad++
	}
	if bad > 0 {
		fmt.Printf("%d runbook(s) incomplete\n", bad)
		return 1
	}
	fmt.Printf("all %d runbooks complete\n", len(lib.All()))
	return 0
}

// runBinding implements `runbook run <task> <os>`: D0 dispatches, the binding
// EXECUTES on the target, and the raw observation is printed.  The oracle
// verdict (goal predicate / differential) is applied by the caller or the
// harness; the runner never decides (see internal/runbook).
func runBinding(root string, args []string) int {
	if len(args) < 2 {
		usage()
		return 1
	}
	lib, err := runbook.Load(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "runbook: library:", err)
		return 2
	}
	target := runbook.Plan9
	switch args[1] {
	case "linux":
		target = runbook.Linux
	case "plan9":
		target = runbook.Plan9
	default:
		fmt.Fprintf(os.Stderr, "runbook: unknown OS %q\n", args[1])
		return 1
	}
	b, err := lib.Dispatch(args[0], target)
	if err != nil {
		var de *runbook.DispatchError
		if errors.As(err, &de) {
			fmt.Fprintln(os.Stderr, de.Error())
			if len(de.Known) > 0 {
				fmt.Fprintln(os.Stderr, "covered tasks:", join(de.Known))
			}
			return de.ExitCode() // 4
		}
		fmt.Fprintln(os.Stderr, "runbook:", err)
		return 2
	}
	r := &runbook.Runner{HostShell: "/bin/bash", Timeout: 120 * time.Second}
	if target == runbook.Plan9 {
		ctl := os.Getenv("REV9CTL")
		if ctl == "" {
			ctl = findRev9ctl()
		}
		if ctl != "" {
			r.Guest = &oracle.Guest{Rev9ctl: ctl, CtlDir: filepath.Dir(ctl)}
		}
	}
	rec, err := r.Run(b)
	if err != nil {
		fmt.Fprintln(os.Stderr, "runbook: run:", err)
		return 2
	}
	fmt.Printf("task=%s os=%s oracle=%s origin=%s status=%d\n", rec.Task, rec.OS, rec.Oracle, rec.Origin, rec.Status)
	fmt.Print(rec.Stdout)
	return 0
}

// findRev9ctl walks up from the CWD looking for tools9/rev9ctl.
func findRev9ctl() string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	for {
		cand := filepath.Join(dir, "tools9", "rev9ctl")
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: runbook dispatch <task> [linux|plan9] | list | frontier <task>...")
}

func join(xs []string) string {
	s := ""
	for i, x := range xs {
		if i > 0 {
			s += " "
		}
		s += x
	}
	return s
}

// libraryRoot finds the runbooks/ directory: $RUNBOOKS if set, else the nearest
// runbooks/ walking up from the CWD (so it works from the repo root and from
// tools9/posixrc/ alike).
func libraryRoot() (string, error) {
	if r := os.Getenv("RUNBOOKS"); r != "" {
		return r, nil
	}
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		cand := filepath.Join(dir, "runbooks")
		if fi, err := os.Stat(cand); err == nil && fi.IsDir() {
			return cand, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no runbooks/ directory found (set RUNBOOKS)")
		}
		dir = parent
	}
}
