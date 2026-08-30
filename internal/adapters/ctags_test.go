package adapters

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

func TestCtagsAdapter_Properties(t *testing.T) {
	a := NewCtagsAdapter()
	if a.Name() != "universal-ctags" {
		t.Errorf("expected universal-ctags, got %q", a.Name())
	}
	if a.Category() != "symbols" {
		t.Errorf("expected symbols, got %q", a.Category())
	}
}

func TestCtagsAdapter_IsApplicable(t *testing.T) {
	// ctags indexes any source tree regardless of language or framework,
	// the same way git_history applies to any repository.
	a := NewCtagsAdapter()
	if !a.IsApplicable(nil) {
		t.Error("ctags adapter should always be applicable")
	}
	if !a.IsApplicable(&schema.TinkitCheck{}) {
		t.Error("ctags adapter should be applicable even with empty check")
	}
}

func loadCtagsFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("reading fixture: %v", err)
	}
	return data
}

// TestParseCtagsOutput_FastAPI verifies that the parser extracts definitions
// from real ctags output, normalises paths, and filters out references. The
// fixture was captured with:
//
//	ctags --output-format=json --fields=+n+K -R fixtures/fixture-python-fastapi
func TestParseCtagsOutput_FastAPI(t *testing.T) {
	data := loadCtagsFixture(t, "ctags_fastapi.jsonl")
	// The fixture contains absolute paths from the capture machine. The
	// parser strips the repo prefix through pathfilter.Relative, so we
	// pass the same prefix the fixture carries.
	repoPath := "D:\\Code Repositories\\_Github-Repository\\tinkit-wt-D1\\fixtures\\fixture-python-fastapi"

	symbols, err := parseCtagsOutput(data, repoPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(symbols) == 0 {
		t.Fatal("expected symbols from a Python repo, got none")
	}

	// Build a lookup for spot-checking.
	byName := make(map[string]schema.SymbolEntry)
	for _, s := range symbols {
		byName[s.Name] = s
	}

	// "login" is a function definition in auth/routes.py.
	login, ok := byName["login"]
	if !ok {
		t.Fatal("expected 'login' symbol")
	}
	if len(login.Defs) != 1 {
		t.Fatalf("login defs = %d, want 1", len(login.Defs))
	}
	if login.Defs[0].File != "auth/routes.py" {
		t.Errorf("login file = %q, want auth/routes.py", login.Defs[0].File)
	}
	if login.Defs[0].Line != 9 {
		t.Errorf("login line = %d, want 9", login.Defs[0].Line)
	}
	if login.Defs[0].Kind != "function" {
		t.Errorf("login kind = %q, want function", login.Defs[0].Kind)
	}

	// "User" is a class definition in auth/models.py.
	user, ok := byName["User"]
	if !ok {
		t.Fatal("expected 'User' symbol")
	}
	if user.Defs[0].Kind != "class" {
		t.Errorf("User kind = %q, want class", user.Defs[0].Kind)
	}

	// "auth_router" is an import alias (kind="unknown") and must be
	// filtered out -- the brief says definitions only, not references.
	if _, ok := byName["auth_router"]; ok {
		t.Error("auth_router should be filtered out (unknown kind = reference)")
	}
	if _, ok := byName["payments_router"]; ok {
		t.Error("payments_router should be filtered out (unknown kind = reference)")
	}
}

// TestParseCtagsOutput_NoBackslashPaths verifies that every path in the
// output uses forward slashes, even when the fixture was captured on Windows.
// Invariant 4: pathfilter.Relative / pathfilter.Slash only, never
// filepath.ToSlash.
func TestParseCtagsOutput_NoBackslashPaths(t *testing.T) {
	data := loadCtagsFixture(t, "ctags_fastapi.jsonl")
	repoPath := "D:\\Code Repositories\\_Github-Repository\\tinkit-wt-D1\\fixtures\\fixture-python-fastapi"

	symbols, err := parseCtagsOutput(data, repoPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, s := range symbols {
		for _, d := range s.Defs {
			if strings.Contains(d.File, `\`) {
				t.Errorf("symbol %q has backslash path %q", s.Name, d.File)
			}
		}
	}
}

// TestParseCtagsOutput_Sorted verifies that symbols sort by name, and
// definitions within a symbol sort by file then line (section 2.1).
func TestParseCtagsOutput_Sorted(t *testing.T) {
	data := loadCtagsFixture(t, "ctags_fastapi.jsonl")
	repoPath := "D:\\Code Repositories\\_Github-Repository\\tinkit-wt-D1\\fixtures\\fixture-python-fastapi"

	symbols, err := parseCtagsOutput(data, repoPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for i := 1; i < len(symbols); i++ {
		if symbols[i-1].Name >= symbols[i].Name {
			t.Errorf("symbols not sorted: %q >= %q at index %d",
				symbols[i-1].Name, symbols[i].Name, i)
		}
	}

	for _, s := range symbols {
		for j := 1; j < len(s.Defs); j++ {
			prev, cur := s.Defs[j-1], s.Defs[j]
			if prev.File > cur.File {
				t.Errorf("symbol %q defs not sorted by file: %q > %q",
					s.Name, prev.File, cur.File)
			}
			if prev.File == cur.File && prev.Line >= cur.Line {
				t.Errorf("symbol %q defs not sorted by line: %d >= %d in %q",
					s.Name, prev.Line, cur.Line, prev.File)
			}
		}
	}
}

// TestParseCtagsOutput_Empty verifies that empty input produces nil, not an
// empty slice -- the omitempty on SymbolIndex.Symbols means nil serialises
// with no key at all, which is the correct shape for "no symbols found".
func TestParseCtagsOutput_Empty(t *testing.T) {
	symbols, err := parseCtagsOutput([]byte(""), "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if symbols != nil {
		t.Errorf("expected nil for empty input, got %v", symbols)
	}
}

// TestParseCtagsOutput_MalformedLine verifies that a malformed JSON line is
// skipped rather than failing the whole stage. A single corrupt line in
// ctags output must not take down the symbols category.
func TestParseCtagsOutput_MalformedLine(t *testing.T) {
	input := `{"_type":"tag","name":"ok","path":"f.py","line":1,"kind":"function"}
not json at all
{"_type":"tag","name":"also_ok","path":"g.py","line":2,"kind":"class"}
`
	symbols, err := parseCtagsOutput([]byte(input), "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(symbols) != 2 {
		t.Errorf("expected 2 symbols (malformed line skipped), got %d", len(symbols))
	}
}

// A binary called ctags is not necessarily Universal Ctags. Exuberant Ctags
// -- a different program of the same name -- ships with Strawberry Perl and
// sits on PATH on the Windows CI runner. It has no --output-format, so the
// invocation exits 1; the first version of this adapter called that a failed
// stage, and section 8 makes a scan all-or-nothing, so an optional symbol
// index being the wrong vintage of a tool aborted the run and wrote no
// manifest at all -- with eight categories already successfully scanned.
//
// Nothing this adapter does may return StatusFailed. That is invariant 5, and
// this test is the lock on it.
func TestCtagsNeverFailsTheScan(t *testing.T) {
	src, err := os.ReadFile("ctags.go")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(src), "StatusFailed") {
		t.Error("ctags.go returns StatusFailed somewhere; a failed stage aborts the whole scan (section 8), " +
			"and the symbol index is an addition to the output that must never be able to take down the categories that worked")
	}
}

// isUniversalCtags must reject a binary that is not Universal Ctags rather
// than letting the adapter discover it by running an unsupported flag.
func TestIsUniversalCtagsRejectsOtherBinaries(t *testing.T) {
	ctx := context.Background()
	if isUniversalCtags(ctx, filepath.Join(t.TempDir(), "does-not-exist")) {
		t.Error("a missing binary must not be reported as Universal Ctags")
	}
}
