package adapters

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/pathfilter"
)

// walkRepo must visit every non-excluded file whose extension matches any of
// the provided sets, and skip directories the excluder rejects. The two
// extractors previously each ran their own filepath.Walk with identical
// exclusion logic — this test verifies the shared walk produces the same
// file set either extractor would have seen.
func TestWalkRepo_FiltersByExtension(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "auth"), 0o755)
	os.MkdirAll(filepath.Join(dir, "vendor"), 0o755)

	// Files the walk should find.
	os.WriteFile(filepath.Join(dir, "auth", "routes.py"), []byte("# python"), 0o644)
	os.WriteFile(filepath.Join(dir, "app.js"), []byte("// js"), 0o644)
	os.WriteFile(filepath.Join(dir, "schema.sql"), []byte("-- sql"), 0o644)

	// File the walk should skip: excluded directory.
	os.WriteFile(filepath.Join(dir, "vendor", "lib.py"), []byte("# vendored"), 0o644)

	// File the walk should skip: extension not in any set.
	os.WriteFile(filepath.Join(dir, "README.md"), []byte("# readme"), 0o644)

	apiExts := map[string]bool{".py": true, ".js": true}
	dbExts := map[string]bool{".py": true, ".sql": true}

	excluder := pathfilter.NewExcluder(pathfilter.EffectiveExcludes([]string{"vendor/"}))
	files, err := walkRepo(dir, excluder, apiExts, dbExts)
	if err != nil {
		t.Fatalf("walkRepo: %v", err)
	}

	got := make(map[string]bool)
	for _, f := range files {
		got[f.RelPath] = true
	}

	for _, want := range []string{"auth/routes.py", "app.js", "schema.sql"} {
		if !got[want] {
			t.Errorf("expected %q in walk results", want)
		}
	}
	if got["vendor/lib.py"] {
		t.Error("vendor/lib.py should have been excluded")
	}
	if got["README.md"] {
		t.Error("README.md should have been excluded (wrong extension)")
	}
}

// walkRepo must honour the same directory-skip logic the two extractors
// previously each implemented independently.
func TestWalkRepo_SkipsDotDirs(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, ".git", "objects"), 0o755)
	os.WriteFile(filepath.Join(dir, ".git", "objects", "pack.py"), []byte("#"), 0o644)
	os.WriteFile(filepath.Join(dir, "main.py"), []byte("#"), 0o644)

	exts := map[string]bool{".py": true}
	files, err := walkRepo(dir, pathfilter.NewExcluder(nil), exts)
	if err != nil {
		t.Fatalf("walkRepo: %v", err)
	}

	for _, f := range files {
		if f.RelPath == ".git/objects/pack.py" {
			t.Error(".git directory should have been skipped")
		}
	}
}
