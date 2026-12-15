package oracle

import (
	"os/exec"
	"testing"

	"plan9iso/tools9/posixrc"
)

// LEVEL 5 -- the oracle itself.
//
// Levels 1-4 took the oracle as given and asked whether the TRANSLATOR was
// right.  This asks whether the oracle is worth trusting, in three parts:
//
//   SPECIFICITY  an equivalent rewrite must show NO divergence, or the oracle
//                false-alarms and every green result is suspect;
//   SENSITIVITY  a plausible translator bug (a mutant) must be caught, or the
//                oracle is blind and every green result is suspect the other way;
//   BLIND SPOTS  a mutation the oracle *cannot* catch, asserted as a known and
//                deliberate limitation, so trust is calibrated rather than
//                assumed.
//
// The mutation score -- mutants caught / mutants tried -- is the oracle's
// sensitivity.  An oracle that fails specificity wastes trust; one that fails
// sensitivity grants it wrongly.  Both are failures; a documented blind spot is
// neither, as long as it is documented.

type oracleCase struct {
	name string
	sh   string
	seed map[string]string

	// equivalents: rewrites that mean the same thing. Must NOT be flagged.
	equivalents map[string]string
	// mutants: plausible translator bugs. Each MUST be flagged.
	mutants map[string]string
	// blind: mutations the oracle cannot catch (merged streams). Must NOT be
	// flagged -- and their presence here is the point: the limitation is named.
	blind map[string]string
}

func TestOracleSensitivity(t *testing.T) {
	rcPath := findRC(t)
	if rcPath == "" {
		t.Skip("no plan9port rc found (set RC=path)")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("no bash")
	}

	cases := []oracleCase{
		{
			name: "append_vs_clobber",
			sh:   `echo b >> f`,
			seed: map[string]string{"f": "a\n"},
			equivalents: map[string]string{
				// same effect, different spelling
				"explicit": `echo b | tee -a f > /dev/null`,
			},
			mutants: map[string]string{
				"clobbered":  `echo b > f`,  // >> mistranslated as >
				"to_stdout":  `echo b`,      // redirect dropped
				"wrong_file": `echo b >> g`, // target renamed
			},
		},
		{
			name: "redirect_direction",
			sh:   `echo hi > f`,
			seed: map[string]string{"f": "old\n"},
			mutants: map[string]string{
				"appended": `echo hi >> f`, // > mistranslated as >> (seed makes this differ)
				"no_file":  `echo hi`,      // file never created
			},
		},
		{
			name: "quotes_change_words",
			sh:   `echo "a  b"`,
			equivalents: map[string]string{
				"single_quotes": `echo 'a  b'`, // same text: still one word
			},
			mutants: map[string]string{
				"unquoted": `echo a b`, // quotes dropped -> word split
			},
		},
		{
			name: "cmd_subst_value",
			sh:   `echo $(echo fixed)`,
			equivalents: map[string]string{
				"nested_once": `echo ` + "`" + `{echo fixed}`,
			},
			mutants: map[string]string{
				"lost_value": `echo ` + "`" + `{echo OTHER}`, // substitution returns the wrong value
				"no_subst":   `echo $(echo fixed)`,           // brace left literal
			},
		},
		{
			name: "var_expansion",
			sh:   `x=abc; echo "v=${x}"`,
			mutants: map[string]string{
				"wrongvar": `x=abc; echo 'v='^$"xx`,
				"unset":    `echo 'v='^$"x`,
			},
		},
		{
			name: "stderr_to_stdout_pure_stream",
			sh:   `echo ERR >&2`,
			// BLIND SPOT (dedicated, no files): the oracle captures stdout and
			// stderr COMBINED, to match the guest channel's single merged
			// stream.  So a pure stream swap with no file to betray it is
			// invisible: `echo ERR >&2` and `echo ERR` both yield "ERR", and
			// nothing else differs.  This is a deliberate limitation, not a
			// bug -- it is the price of an oracle that works over a channel
			// that merges the streams -- and it is asserted here so trust in
			// the oracle is calibrated rather than assumed.
			blind: map[string]string{
				"stdout_for_stderr": `echo ERR`,
			},
		},
		{
			name: "pipeline_order",
			sh:   `cat f | sort`,
			seed: map[string]string{"f": "pear\napple\n"},
			mutants: map[string]string{
				"reversed": `sort | cat f`,
				"dropped":  `cat f`,
			},
		},
		{
			name: "exit_status",
			sh:   `false || echo recovered`,
			mutants: map[string]string{
				"wrongbranch": `false && echo recovered`,
			},
		},
		{
			name: "redirect_stream_vs_file",
			sh:   `echo ERR >&2 2> e.txt; echo done`,
			mutants: map[string]string{
				"dropdup": `echo ERR; echo done`, // fd-dup lost AND file never made
			},
		},
	}

	totalMutants, caughtMutants := 0, 0
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			want, err := Run("bash", c.sh, c.seed)
			if err != nil {
				t.Fatalf("bash run: %v", err)
			}

			// SPECIFICITY: the faithful translation and every equivalent rewrite
			// must show no divergence.
			faithful, err := posixrc.Translate(c.sh)
			if err != nil {
				t.Fatalf("translate %q: %v", c.sh, err)
			}
			if got, err := Run(rcPath, faithful, c.seed); err != nil {
				t.Fatalf("rc run (faithful): %v", err)
			} else if d := Compare(want, got); d.Caught() {
				t.Errorf("SPECIFICITY FAIL: flags the FAITHFUL translation on %s\n bash=%q rc=%q",
					d.Any(), c.sh, faithful)
			}
			for name, eq := range c.equivalents {
				got, err := Run(rcPath, eq, c.seed)
				if err != nil {
					t.Fatalf("rc run (equivalent %s): %v", name, err)
				}
				if d := Compare(want, got); d.Caught() {
					t.Errorf("SPECIFICITY FAIL: flags equivalent %q on %s\n bash=%q rc=%q",
						name, d.Any(), c.sh, eq)
				}
			}

			// SENSITIVITY: every mutant must be caught.
			for name, mrc := range c.mutants {
				totalMutants++
				got, err := Run(rcPath, mrc, c.seed)
				if err != nil {
					t.Fatalf("rc run (mutant %s): %v", name, err)
				}
				if d := Compare(want, got); d.Caught() {
					caughtMutants++
					t.Logf("  mutant %-20s caught on %s", name, d.Any())
				} else {
					t.Errorf("SENSITIVITY FAIL: MISSES mutant %q\n bash=%q bad rc=%q", name, c.sh, mrc)
				}
			}

			// BLIND SPOTS: documented mutations the oracle cannot see.  We assert
			// it does NOT flag them -- the limitation is known, not a surprise.
			for name, brc := range c.blind {
				got, err := Run(rcPath, brc, c.seed)
				if err != nil {
					t.Fatalf("rc run (blind %s): %v", name, err)
				}
				if d := Compare(want, got); d.Caught() {
					t.Errorf("BLIND SPOT mislabelled: oracle DID catch %q on %s -- move it to mutants",
						name, d.Any())
				} else {
					t.Logf("  blind %-20s correctly NOT caught (merged streams)", name)
				}
			}
		})
	}
	t.Logf("mutation score: %d/%d mutants caught", caughtMutants, totalMutants)
}

// TestOracleCatchesMissingAndExtraFiles pins the blind spot this level found and
// fixed: an asymmetric file comparison (iterating only the bash side) is blind
// to a file the rc run FAILS to create, and to one it creates that bash did not.
// Compare is symmetric, so both are caught.
func TestOracleCatchesMissingAndExtraFiles(t *testing.T) {
	rcPath := findRC(t)
	if rcPath == "" {
		t.Skip("no plan9port rc found (set RC=path)")
	}
	cases := []struct {
		name string
		sh   string
		mrc  string
	}{
		{"missing", `echo hi > f`, `echo hi`},
		{"extra", `echo hi`, `echo hi > extra`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			want, _ := Run("bash", c.sh, nil)
			got, _ := Run(rcPath, c.mrc, nil)
			if d := Compare(want, got); !d.Files {
				t.Errorf("oracle must catch a %s file (bash files=%v rc files=%v)",
					c.name, want.Files, got.Files)
			}
		})
	}
}
