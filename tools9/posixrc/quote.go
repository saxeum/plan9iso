package posixrc

import "strings"

// rc specials needing a quote when they appear in a word (rc(1) "Arguments
// and Variables"): a blank, tab, newline, backslash, or one of
//
//	# ; & | ^ $ ` ' { } ( ) < >
//
// (the lexer also treats " and ! specially).  A backslash is rc's escape
// and line-continuation: a bare trailing one swallows the newline, so
// `echo \` (bash's literal backslash) must be quoted.  A bare `=` in a word
// is the assignment operator to *real* 9front rc (`echo a=b` is "token '='" --
// plan9port rc tolerates it, so the host oracle misses it); quote it too.
const rcSpecials = "#;&|^$`'{}()<> =\\\t\n*?["

// rc glob metacharacters: a *word* containing any of * ? [ is a file pattern.
// These are the only characters rc treats as globs.
func isGlobByte(b byte) bool {
	return b == '*' || b == '?' || b == '['
}

// rcQuoteLit quotes a literal string for rc.  A word needing no quoting is
// emitted bare (idiomatic); else it is single-quoted, with ” for a quote.
func rcQuoteLit(s string) string {
	if s == "" {
		return "''"
	}
	if !needsRCQuote(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func needsRCQuote(s string) bool {
	// glob bytes count too: rcQuoteLit is only ever called for text that must
	// be literal, so a bare * ? [ here would wrongly become a pattern.
	return strings.ContainsAny(s, rcSpecials)
}

// unescapeUnquoted interprets POSIX backslash escapes in an *unquoted* bash
// literal, returning the text bash would produce and a per-byte mask of which
// bytes are glob-active (an unescaped * ? or [).  In bash, `\c` yields the
// literal c; elsewhere c is itself (with * ? [ active as globs).
func unescapeUnquoted(s string) (string, []bool) {
	var out []byte
	var glob []bool
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\\' && i+1 < len(s) {
			i++
			out = append(out, s[i])
			glob = append(glob, false) // escaped => literal, not a glob
			continue
		}
		// bash complements a glob class with a leading ! or ^ ([!a], [^a]);
		// rc does it with ~ ([~a]).  A verbatim [!a] in rc matches a literal
		// ! or a -- the wrong set -- so rewrite to [~a].  Only a class with a
		// closing ] is a class.
		if c == '[' && i+2 < len(s) && (s[i+1] == '!' || s[i+1] == '^') &&
			strings.IndexByte(s[i+2:], ']') >= 0 {
			out = append(out, '[', '~')
			glob = append(glob, true, true)
			i++ // skip the ! or ^
			continue
		}
		out = append(out, c)
		glob = append(glob, isGlobByte(c))
	}
	return string(out), glob
}

// emitUnquoted writes an unquoted bash literal as rc, preserving globs (so a
// * stays a pattern) while quoting literal runs that need it.  With noGlob, a
// glob byte is forced literal (used for assignment right-hand sides, which rc
// does not glob but bash does not either).
func emitUnquoted(b *strings.Builder, s string, noGlob bool) {
	lit, mask := unescapeUnquoted(s)
	i := 0
	for i < len(lit) {
		g := mask[i] && !noGlob
		j := i
		for j < len(lit) && (mask[j] && !noGlob) == g {
			j++
		}
		run := lit[i:j]
		if g {
			b.WriteString(run) // a glob run: leave bare
		} else {
			b.WriteString(rcQuoteLit(run))
		}
		i = j
	}
}

// unescapeQuoted interprets POSIX escapes inside a bash double-quoted run:
// only \ $ ` " and newline are escapes; before any other character a backslash
// is retained literally.
func unescapeQuoted(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\\' && i+1 < len(s) {
			switch s[i+1] {
			case '$', '`', '"', '\\':
				b.WriteByte(s[i+1])
				i++
				continue
			}
		}
		b.WriteByte(c)
	}
	return b.String()
}
