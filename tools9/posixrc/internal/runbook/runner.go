package runbook

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"plan9iso/tools9/posixrc/internal/oracle"
)

// RunRecord is what one run of a binding produced, with the oracle verdict.
// The last two fields are the point: the DISPATCH source (which layer decided)
// and whether the oracle is goal or differential (#30's "records goal-vs-
// differential per run").
type RunRecord struct {
	Task    string     `json:"task"`
	OS      Target     `json:"os"`
	Binding string     `json:"binding"`
	Oracle  OracleKind `json:"oracle"`
	// Origin is "runbook" when D0 dispatched, "fallback" when the caller had to
	// propose a plan (exit 4).  Base-unsafe runs are exactly the fallbacks.
	Origin string `json:"origin"`
	Status int    `json:"status"`
	Stdout string `json:"stdout"`
	Stderr string `json:"stderr"`
	// Pass is the oracle's verdict.  For a goal oracle the caller supplies the
	// predicate result; for a differential oracle it is the comparison.
	Pass   bool   `json:"pass"`
	Detail string `json:"detail,omitempty"`
	// BaseUnsafe marks a run that went through the exit-4 fallback: coverage
	// delimits where the base is trustworthy, so these are scored separately.
	BaseUnsafe bool `json:"base_unsafe,omitempty"`
}

// Runner executes bindings.  It is deliberately thin: the point of #30 is that
// the binding EXECUTES (dispatch, not text-in-prompt), and the declared oracle
// decides -- not the runner.
type Runner struct {
	// Guest, when non-nil, runs Plan 9 bindings on the real target (the
	// authoritative oracle).  A host-only run is a fast filter, never the
	// verdict -- the cross-compilation lesson (the `=`-in-a-word bug).
	Guest *oracle.Guest
	// HostShell runs Linux bindings locally (bash).  Defaults to /bin/bash.
	HostShell string
	Timeout   time.Duration
}

// Run executes a dispatched binding and returns its raw record.  It does NOT
// decide pass/fail: that is the oracle's job (goal predicate or differential
// comparison), applied by the caller via CheckGoal / CheckDifferential.
func (r *Runner) Run(b *Binding) (*RunRecord, error) {
	rec := &RunRecord{
		Task:    b.Runbook.Task,
		OS:      b.OS,
		Binding: b.Path,
		Oracle:  b.Runbook.Oracle,
		Origin:  "runbook",
	}
	switch b.OS {
	case Linux:
		sh := r.HostShell
		if sh == "" {
			sh = "/bin/bash"
		}
		res, err := runHostScript(sh, b.Path, r.timeout())
		if err != nil {
			return nil, err
		}
		rec.Status, rec.Stdout, rec.Stderr = res.Status, res.Stdout, res.Stderr
	case Plan9:
		if r.Guest == nil {
			return nil, fmt.Errorf("run %s on plan9 needs a guest (the authoritative oracle)", b.Runbook.Task)
		}
		res, err := r.Guest.Run(readBindingFile(b.Path), nil)
		if err != nil {
			return nil, err
		}
		rec.Status, rec.Stdout, rec.Stderr = res.Status, res.Stdout, res.Stderr
	default:
		return nil, fmt.Errorf("unknown target %q", b.OS)
	}
	return rec, nil
}

// CheckGoal applies a goal oracle: the caller states the predicate's verdict
// (often via a VM-only or manual check -- e.g. "a listener is on the port",
// "the binary printed X").  The runner never invents a verdict.
func CheckGoal(rec *RunRecord, ok bool, detail string) {
	rec.Pass = ok
	rec.Detail = detail
}

// CheckDifferential applies a differential oracle: the Linux result is the
// reference for the Plan 9 one.  Both records must have been produced by the
// SAME binding inputs; this only compares their observations.
func CheckDifferential(want, got *RunRecord) {
	d := oracle.Compare(resultOf(want), resultOf(got))
	got.Pass = !d.Caught()
	got.Detail = d.Any()
}

func resultOf(r *RunRecord) oracle.Result {
	return oracle.Result{Status: r.Status, Stdout: r.Stdout, Stderr: r.Stderr, Files: map[string]string{}}
}

// --- host execution ---------------------------------------------------------

func (r *Runner) timeout() time.Duration {
	if r.Timeout > 0 {
		return r.Timeout
	}
	return 60 * time.Second
}

// runHostScript runs a Linux binding with bash, capturing combined output.
func runHostScript(shell, path string, timeout time.Duration) (oracle.Result, error) {
	cmd := exec.Command(shell, path)
	var combined bytes.Buffer
	cmd.Stdout = &combined
	cmd.Stderr = &combined
	done := make(chan error, 1)
	if err := cmd.Start(); err != nil {
		return oracle.Result{}, err
	}
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		res := oracle.Result{Stdout: combined.String()}
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				res.Status = ee.ExitCode()
			} else {
				return oracle.Result{}, err
			}
		}
		return res, nil
	case <-time.After(timeout):
		cmd.Process.Kill()
		return oracle.Result{}, fmt.Errorf("binding timed out after %s", timeout)
	}
}

func readBindingFile(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return "echo 'cannot read binding: " + strings.ReplaceAll(err.Error(), "'", "") + "'"
	}
	return string(b)
}

// FileExists is a small helper for tests and callers.
func FileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// BindingName returns the file name of a binding (for display).
func BindingName(path string) string { return filepath.Base(path) }
