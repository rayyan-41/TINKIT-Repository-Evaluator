package pathfilter

import (
	"path/filepath"
	"regexp"
	"strings"
)

// alwaysExcluded are directories no analysis tool should ever descend into.
//
// .tinkit is the load-bearing one: `tinkit init` fills .tinkit/bin with tool
// binaries tens of megabytes each, and .tinkit/latest with Tinkit's own output.
// Feeding those back to the tools is at best wasted work and at worst fatal --
// checkov crashes outright when it walks its own PyInstaller executable, so on
// any repo where init had been run the platforms stage failed every time.
var alwaysExcluded = []string{".tinkit", ".git"}

// EffectiveExcludes combines the user's configured exclusions with the ones
// Tinkit always applies, preserving order and dropping duplicates.
func EffectiveExcludes(configured []string) []string {
	seen := make(map[string]bool, len(configured)+len(alwaysExcluded))
	out := make([]string, 0, len(configured)+len(alwaysExcluded))
	for _, p := range append(append([]string{}, alwaysExcluded...), configured...) {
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
