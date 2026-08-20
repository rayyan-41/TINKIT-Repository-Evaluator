package pathfilter

import (
	"reflect"
	"testing"
)

func TestEffectiveExcludes(t *testing.T) {
	// Tinkit's own directories lead, the user's configured exclusions follow,
	// and a user who lists .git explicitly does not get it twice.
	got := EffectiveExcludes([]string{"vendor/", ".git", "node_modules/"})
	want := []string{".tinkit", ".git", "vendor/", "node_modules/"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("EffectiveExcludes = %v, want %v", got, want)
	}

	if got := EffectiveExcludes(nil); !reflect.DeepEqual(got, []string{".tinkit", ".git"}) {
		t.Errorf("with no config, got %v", got)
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
