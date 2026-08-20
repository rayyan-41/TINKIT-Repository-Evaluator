package detector

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/engine/detector/rules"
	"github.com/rayyan-41/Tinkit/internal/pathfilter"
)

// SignalEvaluator answers detector signals against a repository.
//
// It indexes the tree once and content-matches every pattern in a single pass.
// Previously each signal walked the whole repo itself: with ~30 rules averaging
// three signals each, `check` traversed the tree ninety times and re-read every
// text file once per content pattern. On a fixture that is invisible; on a
// large repo it is the dominant cost of the command the design doc requires to
// finish in seconds.
//
// None of those walks consulted the user's exclude patterns either, so
// node_modules and vendor were indexed and read no matter what the config said.
type SignalEvaluator struct {
	repoPath string
	excluder *pathfilter.Excluder

	indexed bool
	files   []indexedFile
	dirs    map[string]bool
	exts    map[string]bool
	// bases maps a filename to the first repo-relative path it was seen at, so
	// a signal can report where the file actually is.
	bases map[string]string

	// contentHits records, per pattern, whether a prescan found it. A pattern
	// absent from the map has not been prescanned and is evaluated on demand.
	contentHits map[string]bool
}

type indexedFile struct {
	// rel is the repo-relative path in forward-slash form.
	rel  string
	path string
	text bool
}

func NewSignalEvaluator(repoPath string) *SignalEvaluator {
	return NewSignalEvaluatorWithExcludes(repoPath, nil)
}

// NewSignalEvaluatorWithExcludes builds an evaluator that honours the repo's
// configured exclude patterns alongside Tinkit's own always-excluded dirs.
func NewSignalEvaluatorWithExcludes(repoPath string, excludes []string) *SignalEvaluator {
	return &SignalEvaluator{
		repoPath:    repoPath,
		excluder:    pathfilter.NewExcluder(pathfilter.EffectiveExcludes(excludes)),
		contentHits: map[string]bool{},
	}
}

// index walks the repository once, recording what every signal type needs.
func (e *SignalEvaluator) index() {
	if e.indexed {
		return
	}
	e.indexed = true
	e.dirs = map[string]bool{}
	e.exts = map[string]bool{}
	e.bases = map[string]string{}

	filepath.Walk(e.repoPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			// An unreadable entry is skipped, not fatal.
			return nil
		}

		rel, relErr := filepath.Rel(e.repoPath, path)
		if relErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)

		if info.IsDir() {
			if rel == "." {
				return nil
			}
			if shouldSkipDir(path) || e.excluder.Matches(rel) {
				return filepath.SkipDir
			}
			e.dirs[info.Name()] = true
			return nil
		}

		if e.excluder.Matches(rel) {
			return nil
		}

		e.files = append(e.files, indexedFile{rel: rel, path: path, text: isTextFile(path)})
		if _, seen := e.bases[info.Name()]; !seen {
			e.bases[info.Name()] = rel
		}
		if ext := filepath.Ext(path); ext != "" {
			e.exts[ext] = true
		}
		return nil
	})
}

// Prescan evaluates every content signal in one pass over the repository's text
// files, so the tree is read once regardless of how many rules ask about it.
func (e *SignalEvaluator) Prescan(signals []rules.Signal) {
	e.index()

	type matcher struct {
		pattern string
		re      *regexp.Regexp
	}

	var matchers []matcher
	seen := map[string]bool{}
	for _, sig := range signals {
		if sig.Type != "file_content_pattern" && sig.Type != "file_content_regex" {
			continue
		}
		if seen[sig.Pattern] {
			continue
		}
		seen[sig.Pattern] = true

		m := matcher{pattern: sig.Pattern}
		if sig.Type == "file_content_regex" {
			re, err := regexp.Compile(sig.Pattern)
			if err != nil {
				// An uncompilable rule pattern matches nothing rather than
				// failing the run.
				e.contentHits[sig.Pattern] = false
				continue
			}
			m.re = re
		}
		matchers = append(matchers, m)
		e.contentHits[sig.Pattern] = false
	}

	if len(matchers) == 0 {
		return
	}

	remaining := len(matchers)
	for _, f := range e.files {
		if remaining == 0 {
			break
		}
		if !f.text {
			continue
		}

		file, err := os.Open(f.path)
		if err != nil {
			continue
		}

		scanner := bufio.NewScanner(file)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for scanner.Scan() {
			line := scanner.Text()
			for i := range matchers {
				m := &matchers[i]
				if m.pattern == "" || e.contentHits[m.pattern] {
					continue
				}
				hit := false
				if m.re != nil {
					hit = m.re.MatchString(line)
				} else {
					hit = strings.Contains(line, m.pattern)
				}
				if hit {
					e.contentHits[m.pattern] = true
					remaining--
				}
			}
			if remaining == 0 {
				break
			}
		}
		file.Close()
	}
}

func (e *SignalEvaluator) EvaluateSignal(sig rules.Signal) (bool, string, error) {
	switch sig.Type {
	case "file_content_pattern":
		return e.evaluateFileContent(sig.Pattern, false)
	case "file_content_regex":
		return e.evaluateFileContent(sig.Pattern, true)
	case "file_exists":
		return e.evaluateFileExists(sig.Pattern)
	case "manifest_exists":
		return e.evaluateManifestExists(sig.Pattern)
	case "file_extension":
		return e.evaluateFileExtension(sig.Pattern)
	case "directory_name":
		return e.evaluateDirectoryName(sig.Pattern)
	default:
		return false, "", nil
	}
}

// evaluateFileContent answers from the prescan when one has run, and otherwise
// scans on demand.
//
// file_content_pattern is a literal substring, matching the plain-text
// examples in design doc §7.5. It used to be compiled as a regex, which
// silently broke every rule whose "pattern" contained regex metacharacters:
// `require('express')` compiles to a regex matching `require'express'`, so
// Express was undetectable, and `Flask(__name__)` had the same problem.
// Rules that genuinely want a regex now say so with file_content_regex.
func (e *SignalEvaluator) evaluateFileContent(pattern string, asRegex bool) (bool, string, error) {
	if hit, ok := e.contentHits[pattern]; ok {
		if hit {
			return true, "import pattern matched: " + pattern, nil
		}
		return false, "", nil
	}

	sigType := "file_content_pattern"
	if asRegex {
		sigType = "file_content_regex"
	}
	e.Prescan([]rules.Signal{{Type: sigType, Pattern: pattern}})

	if e.contentHits[pattern] {
		return true, "import pattern matched: " + pattern, nil
	}
	return false, "", nil
}

func (e *SignalEvaluator) evaluateFileExists(pattern string) (bool, string, error) {
	return e.locate(pattern, "file found: ")
}

// evaluateManifestExists finds a dependency manifest anywhere in the tree.
//
// It used to stat repoPath/pattern and nothing else, so a manifest one
// directory down was invisible: a repo with app/package.json reported "no
// manifest files found" and skipped the dependencies stage entirely. Any
// layout that is not a single package at the root -- a monorepo, a frontend
// beside a backend, a python package under src/ -- lost the category.
func (e *SignalEvaluator) evaluateManifestExists(pattern string) (bool, string, error) {
	return e.locate(pattern, "manifest found: ")
}

// locate reports whether a file with the given name or glob exists, naming
// where it was found.
func (e *SignalEvaluator) locate(pattern, prefix string) (bool, string, error) {
	// The root is checked first: it is the common case and needs no index.
	if matches, err := filepath.Glob(filepath.Join(e.repoPath, pattern)); err == nil && len(matches) > 0 {
		return true, prefix + pattern, nil
	}

	e.index()
	if where, ok := e.bases[pattern]; ok {
		if where != pattern {
			return true, prefix + where, nil
		}
		return true, prefix + pattern, nil
	}
	return false, "", nil
}

func (e *SignalEvaluator) evaluateFileExtension(ext string) (bool, string, error) {
	e.index()
	if e.exts[ext] {
		return true, "files with extension " + ext + " found", nil
	}
	return false, "", nil
}

func (e *SignalEvaluator) evaluateDirectoryName(name string) (bool, string, error) {
	e.index()
	if e.dirs[name] {
		return true, "directory found: " + name, nil
	}
	return false, "", nil
}

func shouldSkipDir(path string) bool {
	base := filepath.Base(path)
	skipDirs := []string{".git", "node_modules", "vendor", ".tinkit", "__pycache__", ".venv", "venv"}
	for _, d := range skipDirs {
		if base == d {
			return true
		}
	}
	return false
}

func isTextFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	textExts := []string{
		".go", ".py", ".js", ".jsx", ".ts", ".tsx", ".java", ".rb", ".rs",
		".c", ".cpp", ".h", ".hpp", ".cs", ".php", ".swift", ".kt",
		".yml", ".yaml", ".json", ".toml", ".xml", ".html", ".css", ".scss",
		".md", ".txt", ".sh", ".bash", ".zsh", ".fish",
		".tf", ".hcl", ".sql", ".graphql", ".proto",
	}
	for _, t := range textExts {
		if ext == t {
			return true
		}
	}
	return false
}
