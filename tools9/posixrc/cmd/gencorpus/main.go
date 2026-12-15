// Command gencorpus emits a decidable corpus, one sequence per line.
//
//	gencorpus [-n N] [-seed S]
//
// Lines contain no leading '#' and are never empty, so a shell `while read`
// can consume them directly.  See the package doc for the Csmith rule.
package main

import (
	"flag"
	"fmt"
	"os"

	"plan9iso/tools9/posixrc/internal/gencorpus"
)

func main() {
	n := flag.Int("n", 50, "number of sequences to emit")
	seed := flag.Int64("seed", 1, "PRNG seed (reproducible corpus)")
	flag.Parse()
	for _, line := range gencorpus.Corpus(*seed, *n) {
		fmt.Println(line)
	}
	_ = os.Stdout
}
