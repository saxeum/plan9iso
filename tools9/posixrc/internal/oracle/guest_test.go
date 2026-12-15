package oracle

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"plan9iso/tools9/posixrc"
)

// guestRev9ctl locates tools9/rev9ctl relative to the module.
func guestRev9ctl(t *testing.T) *Guest {
	// tools9/posixrc/internal/oracle -> tools9/
	root := filepath.Clean(filepath.Join("..", "..", "..")) // tools9/
	ctl, err := filepath.Abs(filepath.Join(root, "rev9ctl"))
	if err != nil {
		t.Fatalf("abs path: %v", err)
	}
	absRoot, _ := filepath.Abs(root)
	return &Guest{Rev9ctl: ctl, CtlDir: absRoot}
}

// TestGuestDifferential is the authoritative oracle (#26): for each case, run
// the bash input on the host and the *translated* rc on the 9front guest, and
// require the same exit status, normalized stdout, and touched files.
//
// Set ORACLE_GUEST=0 to skip (e.g. no guest channel).  Off by default?  No: it
// runs when the channel answers and skips cleanly otherwise.
func TestGuestDifferential(t *testing.T) {
	if os.Getenv("ORACLE_GUEST") == "0" {
		t.Skip("ORACLE_GUEST=0")
	}
	g := guestRev9ctl(t)
	if !g.Available() {
		t.Skipf("guest channel not available (%s); skipping authoritative oracle", g.Rev9ctl)
	}

	cases := []struct {
		name string
		seed map[string]string
		sh   string
	}{
		{"plain", nil, `echo hello world`},
		{"stdout_file", nil, `echo alpha > out.txt`},
		{"append", map[string]string{"out.txt": "a"}, `echo b >> out.txt`},
		{"stderr_merge", nil, `echo OUT; echo ERR >&2`},
		{"pipe", map[string]string{"f": "pear\napple\n"}, `cat f | sort`},
		{"andor", nil, `ls /no/such/path 2> /dev/null; echo recovered`},
		{"cmdsubst", nil, `echo $(echo fixed)`},
		{"var_concat", nil, `x=abc; echo ${x}.def`},
		{"dblquote", nil, `echo "hello world"`},
		{"fd_dup", nil, `echo ERR >&2 2> err.txt; cat err.txt`},
		{"redir_order", nil, `echo OUT; echo ERR >&2`},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rcScript, err := posixrc.Translate(c.sh)
			if err != nil {
				t.Fatalf("translate %q: %v", c.sh, err)
			}
			want, err := Run("bash", c.sh, c.seed)
			if err != nil {
				t.Fatalf("bash run: %v", err)
			}
			got, err := g.Run(rcScript, c.seed)
			if err != nil {
				t.Fatalf("guest run: %v", err)
			}
			if (want.Status == 0) != (got.Status == 0) {
				t.Errorf("status: bash=%d guest-rc=%d\n rc: %s", want.Status, got.Status, rcScript)
			}
			if want.Stdout != got.Stdout {
				t.Errorf("stdout:\n bash=%q\n guest-rc=%q\n rc: %s", want.Stdout, got.Stdout, rcScript)
			}
			// symmetric file rule: a file guest-rc fails to create, or creates
			// that bash did not, is a divergence too (see compare.go).
			if FilesDiverge(want, got) {
				t.Errorf("touched files differ:\n bash=%v\n guest-rc=%v\n rc: %s",
					want.Files, got.Files, rcScript)
			}
			_ = exec.Command
		})
	}
}
