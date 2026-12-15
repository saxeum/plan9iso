package coverage

import (
	"fmt"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// nodesIn parses src and returns the set of *syntax.X node types present.
func nodesIn(src string) (map[string]bool, error) {
	f, err := syntax.NewParser().Parse(strings.NewReader(src), "")
	if err != nil {
		return nil, err
	}
	got := map[string]bool{}
	syntax.Walk(f, func(n syntax.Node) bool {
		if n == nil {
			return true
		}
		got[nodeName(n)] = true
		return true
	})
	return got, nil
}

func nodeName(n syntax.Node) string {
	// syntax nodes are pointers to named structs; %T gives "*syntax.X".
	return fmt.Sprintf("%T", n)
}
