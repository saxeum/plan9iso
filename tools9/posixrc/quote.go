package posixrc

import "strings"

// rcQuoteLit quotes an unquoted literal word for rc.  rc's metacharacters
// differ from bash's; the conservative set here is taken from rc(1) "Free
// Carets" and the lexer's special characters.
//
// rc specials (lex.c isword): ! " # $ % & ' ( ) * + , - . / : ; < = > ? @ [ \ ]
// ^ ` { | } ~.  A word needing no quoting is emitted bare (idiomatic); else it
// is single-quoted.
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
	for _, r := range s {
		if strings.ContainsRune("!\"#$%&'()*;<>?@[\\]^`{|}~ \t", r) {
			return true
		}
		// '=' only matters at the start of a word in rc; leave it be mid-word.
		if r == '=' {
			return true
		}
	}
	return false
}

// dqEscape escapes characters that are special inside rc double quotes.
// Inside " ", only ` and " need care (rc still expands $ inside " ").
func dqEscape(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\"", "\\\"")
	s = strings.ReplaceAll(s, "`", "\\`")
	return s
}
