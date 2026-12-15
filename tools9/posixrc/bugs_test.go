package posixrc

import "testing"

// TestSemanticBugs pins the fixes for the divergences the flex corpus found
// (tests/flex.corpus, tests/flexdiff.sh).  Each case once produced rc that
// dropped a glob, ate a backslash, or died with "null list in concatenation".
func TestSemanticBugs(t *testing.T) {
	cases := []struct{ name, in, want string }{
		// globs must stay patterns (were being single-quoted, killing them)
		{"glob-star", "echo *", "echo *"},
		{"glob-suffix", "echo *.go", "echo *.go"},
		{"glob-quest", "echo a?", "echo a?"},
		{"glob-class", "echo [abc]", "echo [abc]"},
		{"glob-assign-literal", "x=*", "x='*'"}, // assignment RHS is not a glob

		// POSIX backslash escapes (rc has none; `\x` must become literal x)
		{"esc-space", `echo a\ b`, "echo 'a b'"},
		{"esc-star", `echo \*`, "echo '*'"},
		{"esc-semicolon", `echo a\;b`, "echo 'a;b'"},
		{"esc-in-dquote-literal", `echo "a\tb"`, `echo 'a\tb'`}, // \t literal in ""; quoted as \ is rc special
		{"esc-in-dquote-dollar", `echo "a\$x"`, `echo 'a$x'`},   // \$ is literal $

		// special parameters (were wrong or a syntax error)
		{"argc", "echo $#", "echo $#*"}, // bash $# == rc $#*
		{"shell-pid", "echo $$", "echo $pid"},
		{"last-bg-pid", "echo $!", "echo $apid"},
		{"length", "echo ${#x}", "echo $#x"}, // unchanged: $#x is rc's length

		// null-safe concatenation (rc $x^y dies when x is empty; $"x does not)
		{"concat-param", "echo ${x}.c", `echo $"x^.c`},
		{"concat-prefix", "echo pre${x}post", `echo pre^$"x^post`},
		{"concat-in-dquote", `echo "x=${y}.c"`, `echo 'x='^$"y^.c`},
		{"bare-param-plain", "echo $x", "echo $x"}, // no ^ => no need for $"

		// tilde: bash expands, rc does not; use rc's $home
		{"tilde-home", "echo ~", "echo $home"},
		{"tilde-slash", "echo ~/sub", "echo $home/sub"},

		// glob class negation: bash [!a]/[^a] must become rc's [~a], else rc
		// matches a literal ! or a -- the wrong set (flex2 corpus).
		{"glob-neg-bang", "echo [!a]*", "echo [~a]*"},
		{"glob-neg-caret", "echo [^a]*", "echo [~a]*"},
		{"glob-neg-multi", "echo [!abc]*", "echo [~abc]*"},
		{"glob-class-plain", "echo [abc]*", "echo [abc]*"}, // a plain class is untouched

		// empty "" contributes nothing; joining parts with ^ would emit a
		// bare ^ (a syntax error), so an empty quoted string becomes ''.
		{"empty-dquote-both", `echo ""a""`, "echo ''^a^''"},
		{"empty-dquote-only", `echo """"`, "echo ''^''"},
		{"empty-dquote-trail", `echo a""`, "echo a^''"},

		// unset: rc has no `unset` builtin; `NAME=()` empties the variable.
		{"unset-one", "unset A", "A=()"},
		{"unset-many", "unset A B", "A=() B=()"},

		// bash "..." makes every expansion one string; rc's bare $x is a
		// list that vanishes when empty, so a quoted param needs $"x.
		{"quoted-param", `echo "$x" end`, `echo $"x end`},
		{"quoted-param-alone", `echo "$x"`, `echo $"x`},
		{"quoted-star", `echo "$*"`, `echo $"*`}, // "$*" joins to one string
		{"quoted-at", `echo "$@"`, `echo $*`},    // "$@" stays a list
		{"quoted-param-concat", `echo "a$x b"`, `echo a^$"x^' b'`},

		// ":" is bash's no-op; rc has none, so map to true.
		{"colon-noop", ":", "true"},
		{"colon-redir", ": > log", "true >log"},

		// $@/$* joined to text is one string in bash; $"* is the rc form
		// (a bare $* would distribute or die "null list in concatenation").
		{"at-concat", "echo x$@y", `echo x^$"*^y`},
		{"star-concat", "echo x$*y", `echo x^$"*^y`},

		// a trailing backslash is rc's line-continuation; quote it.
		{"trailing-backslash", `echo \`, `echo '\'`},
		{"backslash-quoted", `echo "a\tb"`, `echo 'a\tb'`},
		{"prefix-assign-plain", "X=1 echo hi", "X=1 echo hi"}, // no readback: fine
	}
	for _, c := range cases {
		got, err := Translate(c.in)
		if err != nil {
			t.Errorf("%s: Translate(%q) error: %v", c.name, c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s: Translate(%q)\n got: %q\nwant: %q", c.name, c.in, got, c.want)
		}
	}
}
