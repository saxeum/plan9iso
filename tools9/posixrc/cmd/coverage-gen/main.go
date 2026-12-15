// Command coverage-gen writes COVERAGE.md from the coverage table.  Run it
// after changing internal/coverage.Table; TestReadmeIsCurrent enforces it.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"plan9iso/tools9/posixrc/internal/coverage"
)

func main() {
	md, err := coverage.Markdown()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	out := "COVERAGE.md"
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	if err := os.WriteFile(out, []byte(md), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("wrote", filepath.Clean(out))
}
