package posixrc

import "testing"

func TestTranslate(t *testing.T) {
	cases := []struct{ in, want string }{
		{"ls -l", "ls -l"},
		{"ls 2>&1 | grep foo > out.txt", "ls >[2=1] | grep foo >out.txt"},
		{"cmd > out 2>&1", "cmd >out >[2=1]"},
		{"cmd 2> err", "cmd >[2]err"},
		{"cmd &> all", "cmd >all >[2=1]"},
		{"cmd &>> all", "cmd >>all >[2=1]"},
		{"grep foo 1>&2", "grep foo >[1=2]"},
		{"echo ${x}.c", "echo $\"x^.c"},
		{"echo $?", "echo $status"},
		{"echo $@", "echo $*"},
		{"a=$(date)", "a=`{date}"},
		{"VAR=1 cmd a b", "VAR=1 cmd a b"},
		{"cd /foo && make", "cd /foo && make"},
		{"cp a b || echo fail", "cp a b || echo fail"},
		{"sleep 5 &", "sleep 5 &"},
		{"echo hi", "echo hi"},
		{`echo "hello world"`, "echo 'hello world'"},
		{`echo "x=${y}.c"`, "echo 'x='^$\"y^.c"},
		{`echo "a "$x`, "echo 'a '^$\"x"},
	}
	for _, c := range cases {
		got, err := Translate(c.in)
		if err != nil {
			t.Errorf("Translate(%q) error: %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("Translate(%q)\n got: %q\nwant: %q", c.in, got, c.want)
		}
	}
}

func TestRefusals(t *testing.T) {
	// everything outside the subset must refuse, not guess
	refused := []string{
		"if true; then ls; fi",
		"for i in 1 2 3; do echo $i; done",
		"while true; do echo x; done",
		"case $x in a) ls;; esac",
		"f() { ls; }",
		"cat <<EOF\nhi\nEOF",
		"echo $((1+2))",
		"[[ -f x ]]",
		"diff <(ls) <(ls)",
		"echo ${x:-default}",
		"echo ${arr[0]}",
		"local x=1",
		"echo {1..3}",
		"echo ~user",
		`echo "a$(date) b"`,
		`echo "$(echo x)"`, // cmdsubst inside "..." is one string, rc cannot
		"read x",
		"X=1 echo $X", // prefix assign read in the same command
		// an array literal: ignoring Assign.Array used to emit `a=''`,
		// silently dropping the elements.  Found by the coverage test.
		"a=(x y)",
		// `set` is a bash builtin with no rc equivalent; passing it through
		// emits valid rc naming a missing program (#31).
		"set -euo pipefail",
		"set -u",
	}
	for _, in := range refused {
		_, err := Translate(in)
		if err == nil {
			t.Errorf("Translate(%q) = nil error, want refusal", in)
			continue
		}
		if _, ok := err.(*Refusal); !ok {
			t.Errorf("Translate(%q) error %v not a *Refusal", in, err)
		}
	}
}
