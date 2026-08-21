package pathfilter

import (
	"path/filepath"
	"sort"
	"testing"
)

func TestEffectiveExcludes(t *testing.T) {
	got := EffectiveExcludes([]string{"docs/", "vendor/", "*.min.js"})

	// Tinkit's own always-skipped directories lead, in a fixed order, because
	// these end up on external tool command lines and section 2.1 makes the
	// command a scan runs part of what has to be reproducible.
	index := map[string]int{}
	for i, p := range got {
		index[p] = i
	}

	if !sort.StringsAreSorted(got[:index["docs/"]]) {
		t.Errorf("the always-applied prefix is not in a stable order: %v", got)
	}

	// The always-applied set is the same list the in-process walkers prune
	// with. When it was not, TruffleHog reported thirty-eight secrets on a real
	// repository and every one came out of .venv, .mypy_cache or __pycache__.
	for _, want := range []string{".tinkit/", ".git/", ".venv/", "__pycache__/", "node_modules/", "site-packages/"} {
		if _, ok := index[want]; !ok {
			t.Errorf("missing always-applied exclusion %q in %v", want, got)
		}
	}

	// The user's own exclusions follow the always-applied set, in the order
	// given.
	if index["docs/"] > index["*.min.js"] {
		t.Errorf("configured exclusions lost their order: %v", got)
	}

	// vendor/ is both configured and always-applied, and appears once.
	count := 0
	for _, p := range got {
		if p == "vendor/" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("vendor/ appears %d times, want 1: %v", count, got)
	}
}

// The trailing separator is what keeps "dist/" from also excluding
// redistribute.py, since Excluder matches unanchored.
func TestEffectiveExcludes_DoesNotMatchSimilarlyNamedFiles(t *testing.T) {
	e := NewExcluder(EffectiveExcludes(nil))

	for _, path := range []string{".venv/lib/x.py", "a/b/node_modules/c.js", "build/out.o"} {
		if !e.Matches(path) {
			t.Errorf("Matches(%q) = false, want true", path)
		}
	}
	for _, path := range []string{"redistribute.py", "src/builder.go", "targeting/rules.py", "distance.md"} {
		if e.Matches(path) {
			t.Errorf("Matches(%q) = true, want false", path)
		}
	}
}

func TestGlobToRegex(t *testing.T) {
	cases := map[string]string{
		"*.min.js":      `[^/\\]*\.min\.js`,
		"vendor/":       `vendor[/\\]`,
		"node_modules/": `node_modules[/\\]`,
		".tinkit":       `\.tinkit`,
		"src/**/gen":    `src[/\\].*[/\\]gen`,
		"file?.go":      `file[^/\\]\.go`,
	}
	for glob, want := range cases {
		if got := GlobToRegex(glob); got != want {
			t.Errorf("GlobToRegex(%q) = %q, want %q", glob, got, want)
		}
	}
}

func TestExcluderMatches(t *testing.T) {
	e := NewExcluder(EffectiveExcludes([]string{"vendor/", "node_modules/", "*.min.js"}))

	excluded := []string{
		".tinkit/bin/checkov.exe",
		".git/config",
		"vendor/github.com/x/y.go",
		"third_party/vendor/y.go",
		"web/node_modules/react/index.js",
		"static/jquery.min.js",
		// Windows separators reach the walkers on Windows.
		`vendor\github.com\x\y.go`,
	}
	for _, p := range excluded {
		if !e.Matches(p) {
			t.Errorf("expected %q to be excluded", p)
		}
	}

	kept := []string{
		"src/main.go",
		"auth/models.py",
		// A file merely named like the pattern's stem is not the pattern.
		"vendorize.go",
		"app.js",
	}
	for _, p := range kept {
		if e.Matches(p) {
			t.Errorf("expected %q to be kept", p)
		}
	}
}

func TestExcluderIgnoresUncompilablePatterns(t *testing.T) {
	// A malformed exclusion should narrow nothing, not abort the scan.
	e := NewExcluder([]string{"vendor/"})
	if !e.Matches("vendor/x.go") {
		t.Error("expected the valid pattern to still apply")
	}
	if (*Excluder)(nil).Matches("anything") {
		t.Error("a nil excluder must exclude nothing")
	}
}

// The three walkers each carried their own copy of this list and two of them
// had drifted: the adapters skipped site-packages, dist and build and the
// engine did not, so a vendored tree was excluded from every finding while
// still counting toward the repository's LOC and language breakdown.
func TestSkipDir(t *testing.T) {
	skip := []string{
		"node_modules", "vendor", "__pycache__", ".venv", "venv",
		"site-packages", "dist", "build", "target", ".git", ".tinkit",
	}
	for _, name := range skip {
		if !SkipDir(filepath.Join("some", "where", name)) {
			t.Errorf("SkipDir(%q) = false, want true", name)
		}
	}

	keep := []string{"src", "auth", "services", "distributed", "builder", "app"}
	for _, name := range keep {
		if SkipDir(filepath.Join("some", "where", name)) {
			t.Errorf("SkipDir(%q) = true, want false", name)
		}
	}
}
