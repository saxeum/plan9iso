package coverage

import (
	"os"
	"path/filepath"
	"testing"
)

// TestReadmeIsCurrent fails if COVERAGE.md is not exactly what Markdown would
// generate -- so the committed README cannot drift from the table.
func TestReadmeIsCurrent(t *testing.T) {
	want, err := Markdown()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("..", "..", "COVERAGE.md")
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("COVERAGE.md missing (run `go run ./cmd/coverage-gen`): %v", err)
	}
	if string(got) != want {
		t.Fatalf("COVERAGE.md is stale; regenerate with `go run ./cmd/coverage-gen`")
	}
}
