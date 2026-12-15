package returnchan

import "testing"

func TestParseRealL6Errors(t *testing.T) {
	// These are the exact lines the LEVEL 6 run produced (#23, 12c59ae).
	out := "./prog.rc:1: set: directory entry not found: './set'\n" +
		"./prog.rc:3: printf: directory entry not found: './printf'\n" +
		"count=3\n" +
		"RC-DONE\n"
	d := ParseError(out)
	if len(d) != 2 {
		t.Fatalf("want 2 diagnostics, got %d: %+v", len(d), d)
	}
	if d[0].Kind != KindNotFound || d[0].Command != "set" || d[0].Line != 1 {
		t.Errorf("diag0 = %+v", d[0])
	}
	if d[1].Command != "printf" || d[1].Line != 3 {
		t.Errorf("diag1 = %+v", d[1])
	}
}

func TestParseSyntaxError(t *testing.T) {
	d := ParseError("./prog.rc:4: token '=': syntax error\n")
	if len(d) != 1 || d[0].Kind != KindSyntax || d[0].Command != "=" {
		t.Fatalf("got %+v", d)
	}
	if d[0].Line != 4 {
		t.Errorf("line = %d, want 4", d[0].Line)
	}
}

func TestParseNoMatch(t *testing.T) {
	d := ParseError("rc 3524: rc 3531: grep 3534: no matches\n")
	if len(d) != 1 || d[0].Kind != KindNoMatch || d[0].Command != "grep" {
		t.Fatalf("got %+v", d)
	}
}

func TestSymbolicMeaningKnownTools(t *testing.T) {
	for _, c := range []struct{ missing, wantSub string }{
		{"/x/printf", "no printf"},
		{"set", "no rc equivalent"},
	} {
		d := Diagnostic{Kind: KindNotFound, Missing: c.missing}
		got := SymbolicMeaning(d)
		if !contains(got, c.wantSub) {
			t.Errorf("meaning(%q) = %q, want substring %q", c.missing, got, c.wantSub)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
