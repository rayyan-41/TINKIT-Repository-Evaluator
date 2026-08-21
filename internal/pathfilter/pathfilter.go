package pathfilter

import (
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// EffectiveExcludes combines the user's configured exclusions with the ones
// Tinkit always applies, preserving order and dropping duplicates.
//
// The always-applied set is skipDirNames, rendered as "<name>/" patterns. The
// trailing separator is what keeps "dist/" from also excluding
// redistribute.py, since Excluder matches unanchored.
//
// This is the same list the in-process walkers prune with, and it has to be,
// because these patterns are what the external tools are told to skip. When it
// was not -- when the tools were handed only .tinkit, .git and the user's own
// exclusions -- TruffleHog reported thirty-eight secrets on a real repository
// and every one of them came out of .venv, .mypy_cache or __pycache__:
// directories every in-process walker had already decided were not part of the
// codebase. The output was noise, and producing it cost the time to read a
// third of a gigabyte of vendored dependencies.
//
// .tinkit is the load-bearing entry: `tinkit init` fills .tinkit/bin with tool
// binaries tens of megabytes each, and .tinkit/latest with Tinkit's own output.
// Feeding those back to the tools is at best wasted work and at worst fatal --
// checkov crashes outright when it walks its own PyInstaller executable, so on
// any repo where init had been run the platforms stage failed every time.
func EffectiveExcludes(configured []string) []string {
	always := make([]string, 0, len(skipDirNames))
	for name := range skipDirNames {
		always = append(always, name+"/")
	}
	// Deterministic order: these end up on tool command lines, and section 2.1
	// makes the command a scan runs part of what has to be reproducible.
	sort.Strings(always)

	seen := make(map[string]bool, len(configured)+len(always))
	out := make([]string, 0, len(configured)+len(always))
	for _, p := range append(always, configured...) {
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// GlobToRegex translates one of Tinkit's glob-shaped exclude patterns into a
// regular expression.
//
// Every metacharacter is escaped except the glob wildcards, which are mapped:
//
//	**  any run of characters, separators included
//	*   any run of characters within one path segment
//	?   exactly one character within one path segment
func GlobToRegex(pattern string) string {
	// Character classes matching either path separator, so one pattern works
	// on every platform.
	const sep = `[/\\]`
	const notSep = `[^/\\]`

	var b strings.Builder
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		switch c {
		case '*':
			if i+1 < len(pattern) && pattern[i+1] == '*' {
				b.WriteString(".*")
				i++
				continue
			}
			b.WriteString(notSep + "*")
		case '?':
			b.WriteString(notSep)
		case '/', '\\':
			b.WriteString(sep)
		case '.', '+', '(', ')', '|', '^', '$', '[', ']', '{', '}':
			b.WriteByte('\\')
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// Excluder decides whether a repo-relative path is excluded from analysis.
// It is the in-process counterpart to the --exclude/--skip-path flags passed to
// external tools, for the adapters that walk the tree themselves.
type Excluder struct {
	patterns []*regexp.Regexp
}

// NewExcluder compiles a set of glob patterns. Patterns that fail to compile
// are dropped rather than failing the scan: a malformed exclusion should narrow
// nothing, not abort an otherwise good run.
func NewExcluder(globs []string) *Excluder {
	e := &Excluder{}
	for _, g := range globs {
		re, err := regexp.Compile(GlobToRegex(g))
		if err != nil {
			continue
		}
		e.patterns = append(e.patterns, re)
	}
	return e
}

// Matches reports whether path is excluded. The match is unanchored, so
// "vendor/" excludes both "vendor/x.go" and "third_party/vendor/x.go", which is
// what a user listing a directory name means.
func (e *Excluder) Matches(path string) bool {
	if e == nil || len(e.patterns) == 0 {
		return false
	}
	path = filepath.ToSlash(path)
	for _, re := range e.patterns {
		if re.MatchString(path) {
			return true
		}
	}
	return false
}

// skipDirNames are directory names no analysis walk descends into, matched by
// base name at any depth.
//
// This list lived in three places -- the engine walk, the detector evaluator
// and the adapters -- and the three had drifted apart: the adapters skipped
// site-packages, dist and build and the other two did not. So a vendored
// dependency tree was excluded from every finding but still counted toward the
// repository's line totals and language breakdown, and the same repo described
// itself differently depending on which stage was asked.
//
// These are caches and build output rather than a judgement about the code. A
// repository that genuinely keeps sources in one of them can say so, but not
// yet: config `exclude` only adds. That is a real limitation and the reason the
// list stays short and uncontroversial rather than growing to cover every
// build tool.
var skipDirNames = map[string]bool{
	".git":          true,
	".tinkit":       true,
	".hg":           true,
	".svn":          true,
	".idea":         true,
	".vscode":       true,
	".tox":          true,
	".gradle":       true,
	".next":         true,
	".nuxt":         true,
	".mypy_cache":   true,
	".pytest_cache": true,
	".ruff_cache":   true,
	"node_modules":  true,
	"vendor":        true,
	"__pycache__":   true,
	".venv":         true,
	"venv":          true,
	"site-packages": true,
	"dist":          true,
	"build":         true,
	"target":        true,
}

// SkipDir reports whether a directory should never be descended into.
func SkipDir(path string) bool {
	return skipDirNames[filepath.Base(path)]
}
