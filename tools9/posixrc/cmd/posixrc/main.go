// Command posixrc translates a POSIX/bash command line to Plan 9 rc, or
// refuses it (exit 3) if the input is outside the translatable subset.
//
//	posixrc 'ls -l 2>&1 | grep foo > out.txt'
//	echo 'cd /x && make' | posixrc
//
// Exit: 0 ok, 1 usage, 2 parse error, 3 refusal.
package main

import (
	"fmt"
	"io"
	"os"

	"plan9iso/tools9/posixrc"
)

func main() {
	input, err := readInput(os.Args[1:], os.Stdin)
	if err != nil {
		fmt.Fprintln(os.Stderr, "read stdin:", err)
		os.Exit(1)
	}
	out, err := posixrc.Translate(input)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		var ref *posixrc.Refusal
		if asRefusal(err, &ref) {
			os.Exit(3)
		}
		os.Exit(2)
	}
	fmt.Println(out)
}

func joinArgs(a []string) string {
	out := ""
	for i, s := range a {
		if i > 0 {
			out += " "
		}
		out += s
	}
	return out
}

func asRefusal(err error, target **posixrc.Refusal) bool {
	if r, ok := err.(*posixrc.Refusal); ok {
		*target = r
		return true
	}
	return false
}

// readInput returns the text to translate: the joined argv if any were given,
// otherwise ALL of stdin.  Reading stdin whole matters: a script piped in must
// be translated as one multi-statement file, not truncated to its first line
// (which would silently drop every statement after the first -- the failure
// mode this tool exists to avoid).
func readInput(args []string, stdin io.Reader) (string, error) {
	if len(args) > 0 {
		return joinArgs(args), nil
	}
	b, err := io.ReadAll(stdin)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
