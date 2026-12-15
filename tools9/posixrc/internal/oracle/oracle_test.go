package oracle

import (
	"os"
	"os/exec"
	"testing"

	"plan9iso/tools9/posixrc"
)

func findRC(t *testing.T) string {
	for _, p := range []string{
		"/usr/lib/plan9/bin/rc",
		os.Getenv("RC"),
	} {
		if p == "" {
			continue
		}
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// TestDifferential is the keystone (#26): for each corpus case, translate bash
// -> rc, run both, and require the same exit status, stdout, and touched files.
func TestDifferential(t *testing.T) {
	rcPath := findRC(t)
	if rcPath == "" {
		t.Skip("no plan9port rc found (set RC=path); skipping differential oracle")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("no bash")
	}

	// corpus: bash input, with a seeded sandbox where needed
	cases := []struct {
		name string
		seed map[string]string
		sh   string
	}{
		{"plain", nil, `echo hello world`},
		{"stdout_to_file", nil, `echo alpha > out.txt`},
		{"append", map[string]string{"out.txt": "a\n"}, `echo b >> out.txt`},
		{"stderr_merge", nil, `echo OUT; echo ERR >&2`},
		{"stderr_to_file", nil, `echo ERR >&2 2> err.txt; echo done`},
		{"both_to_file", nil, `echo OUT; echo ERR >&2`},
		{"pipe", map[string]string{"f": "pear\napple\n"}, `cat f | sort`},
		{"andor", nil, `false || echo recovered`},
		{"cmdsubst", nil, `echo $(echo fixed)`},
		{"var_concat", nil, `x=abc; echo ${x}.def`},
		{"exit_status_fail", nil, `ls /no/such/path 2> /dev/null; echo done`},
		{"dblquote", nil, `echo "hello world"`},
		{"dblquote_expand", nil, `x=abc; echo "val is ${x}"`},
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
			got, err := Run(rcPath, rcScript, c.seed)
			if err != nil {
				t.Fatalf("rc run: %v", err)
			}
			if want.Status != got.Status {
				t.Errorf("status: bash=%d rc=%d\n rc script: %s", want.Status, got.Status, rcScript)
			}
			if want.Stdout != got.Stdout {
				t.Errorf("stdout:\n bash=%q\n rc  =%q\n rc script: %s", want.Stdout, got.Stdout, rcScript)
			}
			// symmetric file rule: a file rc fails to create, or creates that
			// bash did not, is a divergence (see compare.go, level 5).
			if FilesDiverge(want, got) {
				t.Errorf("touched files differ:\n bash=%v\n rc  =%v\n rc script: %s",
					want.Files, got.Files, rcScript)
			}
		})
	}
}
