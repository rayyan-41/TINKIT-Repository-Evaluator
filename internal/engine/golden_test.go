package engine

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/config"
	"github.com/rayyan-41/Tinkit/internal/schema"
)

var updateGolden = flag.Bool("update-golden", false, "rewrite the golden files from the current output")

// Golden files, per design doc §14 and Phase 8.
//
// The existing integration tests assert structural invariants -- that pointers
// resolve, that archives are self-contained, that two runs are byte-identical.
// Those catch a broken writer. They cannot catch a detector that quietly stops
// recognizing SQLAlchemy, or an applicability rule that flips a category to
// not_applicable, because every one of those outputs is internally consistent.
// A checked-in expected result is what makes that kind of regression visible.
//
// Only `check` is covered: it depends on no external tool, so the golden files
// stay meaningful on a machine that has never run `tinkit init`, and in CI.
//
// Regenerate with:
//
//	go test ./internal/engine -run TestGolden -update-golden
//
// and read the diff before committing it -- a golden file updated without being
// read is worse than no golden file.
func TestGoldenCheck(t *testing.T) {
	fixtures, err := filepath.Glob(filepath.Join("..", "..", "fixtures", "fixture-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(fixtures) == 0 {
		t.Fatal("no fixtures found")
	}

	for _, fixture := range fixtures {
		name := filepath.Base(fixture)
		t.Run(name, func(t *testing.T) {
			check, err := RunCheck(fixture, config.DefaultConfig())
			if err != nil {
				t.Fatalf("RunCheck: %v", err)
			}

			got, err := json.MarshalIndent(normalizeCheck(check), "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, '\n')

			goldenPath := filepath.Join("testdata", "golden", name+".check.json")
			if *updateGolden {
				if err := os.MkdirAll(filepath.Dir(goldenPath), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(goldenPath, got, 0o644); err != nil {
					t.Fatal(err)
				}
				t.Logf("wrote %s", goldenPath)
				return
			}

			want, err := os.ReadFile(goldenPath)
			if err != nil {
				t.Fatalf("reading golden file: %v (run with -update-golden to create it)", err)
			}

			if string(got) != string(normalizeNewlines(want)) {
				t.Errorf("check output does not match %s\n--- got ---\n%s", goldenPath, got)
			}
		})
	}
}

// normalizeCheck strips the fields that legitimately differ between runs and
// between machines. Everything that survives is a claim about the repository
// itself, which is what the golden file is for.
func normalizeCheck(check *schema.TinkitCheck) *schema.TinkitCheck {
	out := *check
	out.CheckID = ""
	out.GeneratedAt = ""
	out.DurationMs = 0
	// The absolute path, the commit and the dirty flag describe the checkout,
	// not the repository's contents.
	out.Repo = schema.RepoInfo{}
	// Estimate is kept: it is a pure function of the repository's size and
	// shape, so a change in it is a real change in what check concluded.
	return &out
}

// normalizeNewlines undoes git's CRLF checkout on Windows, so the same golden
// file compares equal on every platform.
func normalizeNewlines(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		if b[i] == '\r' && i+1 < len(b) && b[i+1] == '\n' {
			continue
		}
		out = append(out, b[i])
	}
	return out
}
