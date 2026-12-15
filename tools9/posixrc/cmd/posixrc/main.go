// Command posixrc translates a POSIX/bash command line to Plan 9 rc, or
// refuses it (exit 3) if the input is outside the translatable subset.
//
//	posixrc 'ls -l 2>&1 | grep foo > out.txt'
//	echo 'cd /x && make' | posixrc
//
// Exit: 0 ok, 1 usage, 2 parse error, 3 refusal.
package main

import (
	"bufio"
	"fmt"
	"os"

	"plan9iso/tools9/posixrc"
)

func main() {
	args := os.Args[1:]
	var input string
	if len(args) > 0 {
		input = joinArgs(args)
	} else {
		s := bufio.NewScanner(os.Stdin)
		s.Buffer(make([]byte, 0, 1<<20), 1<<20)
		if s.Scan() {
			input = s.Text()
		}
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
