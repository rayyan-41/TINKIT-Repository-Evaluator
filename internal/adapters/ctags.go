package adapters

import (
	"bufio"
	"context"
	"encoding/json"
	"os/exec"
	"sort"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/pathfilter"
	"github.com/rayyan-41/Tinkit/internal/schema"
	"github.com/rayyan-41/Tinkit/internal/tools"
)

// CtagsAdapter runs universal-ctags to produce a symbol index: "where is this
// function defined?" is the single most common question an agent shells out to
// grep for, and stopping that is Tinkit's entire purpose. The tool is already
// pinned in tinkit.lock, downloaded by init, and smoke-tested in the Docker
// build -- but was referenced by no adapter until this one.
type CtagsAdapter struct{}

func NewCtagsAdapter() *CtagsAdapter {
	return &CtagsAdapter{}
}

func (a *CtagsAdapter) Name() string {
	return "universal-ctags"
}

func (a *CtagsAdapter) Category() string {
	return "symbols"
}

// IsApplicable reports true unconditionally: ctags indexes any source tree
// regardless of language or framework, the same way git_history applies to
// any repository. There is no check-stage signal to consult because no
// combination of languages or frameworks makes symbol indexing inapplicable.
func (a *CtagsAdapter) IsApplicable(check *schema.TinkitCheck) bool {
	return true
}

func (a *CtagsAdapter) Run(ctx context.Context, repoPath string, opts RunOptions) (*CategoryResult, error) {
	bin, installed := opts.Lookup("ctags")
	if !installed {
		return ToolNotInstalled("symbols", "ctags", tools.InstallHint("universal-ctags")), nil
	}

	// A binary called ctags is not necessarily the one we need. Exuberant
	// Ctags -- a different, unmaintained program of the same name -- ships
	// with Strawberry Perl and lands on PATH on the Windows CI runner at
	// C:/Strawberry/c/bin/ctags.exe. It has no --output-format, so the
	// invocation below exits 1, and the first version of this adapter
	// reported that as a failed stage. Section 8 makes a scan
	// all-or-nothing, so an optional symbol index being the wrong vintage
	// of a tool took down the eight categories that had worked and the run
	// wrote no manifest at all. That is exactly what invariant 5 forbids.
	if !isUniversalCtags(ctx, bin) {
		return ToolNotInstalled("symbols", "ctags",
			"the ctags on PATH is not Universal Ctags (Exuberant Ctags and its forks do not support --output-format=json). "+
				tools.InstallHint("universal-ctags")), nil
	}

	// --output-format=json: one JSON object per line (JSONL).
	// --fields=+n+K: include line numbers (n) and kind (K) in the output.
	// -R: recurse into subdirectories.
	// --exclude: skip the same directories every other adapter skips
	// (.tinkit, .git, node_modules, ...). Without this, ctags indexes
	// tool binaries in .tinkit/bin and Tinkit's own output in
	// .tinkit/latest, producing symbols from JSON and machine code
	// rather than from the repository's source.
	args := []string{
		"--output-format=json",
		"--fields=+n+K",
		"-R",
	}
	for _, excl := range opts.ExcludePatterns {
		args = append(args, "--exclude", excl)
	}
	args = append(args, repoPath)
	cmd := exec.CommandContext(ctx, bin, args...)
	output, err := cmd.Output()
	if err != nil {
		// not_applicable rather than failed, for the reason above: the
		// symbol index is an addition to the output, and no addition may
		// be able to abort a scan that has already produced eight working
		// categories (section 8, invariant 5). The reason carries the
		// tool's own stderr so the cause is still diagnosable.
		return &CategoryResult{
			Category: "symbols",
			Status:   schema.StatusNotApplicable,
			Reason:   "ctags did not run: " + commandFailureReason(err),
		}, nil
	}

	symbols, err := parseCtagsOutput(output, repoPath)
	if err != nil {
		// Same reasoning as the invocation failure above: an unparseable
		// symbol dump must not abort a scan whose other eight categories
		// succeeded. A ctags fork that accepts --output-format but emits
		// something else would land here.
		return &CategoryResult{
			Category: "symbols",
			Status:   schema.StatusNotApplicable,
			Reason:   "parsing ctags output: " + err.Error(),
		}, nil
	}

	status := schema.StatusSucceededEmpty
	if len(symbols) > 0 {
		status = schema.StatusSucceeded
	}

	return &CategoryResult{
		Category: "symbols",
		Status:   status,
		Symbols:  symbols,
	}, nil
}

// ctagsTag is one line of ctags --output-format=json output. Fields beyond
// these exist in the ctags JSON format (scope, scopeKind, typeref, ...) but
// the symbol index needs only name, path, line, and kind. Parsing the full
// set would carry unused fields through the adapter and into the fixture,
// making both harder to read for no consumer benefit.
type ctagsTag struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Line int    `json:"line"`
	Kind string `json:"kind"`
}

// sourceKinds are the ctags kind values that name a source-code definition.
// ctags also indexes data-format files (JSON, YAML, XML) and reports kinds
// like "object", "string", "array", "number", "boolean" -- those are not
// definitions in the sense the symbol index serves ("where is this function
// defined?") and are excluded here. The set is intentionally broad: a kind
// this project has not seen yet is more likely a new language's definition
// than a new data format's key, and a false positive costs one extra entry
// in the index while a false negative loses a whole class of definitions.
var sourceKinds = map[string]bool{
	"function":    true,
	"method":      true,
	"subroutine":  true,
	"class":       true,
	"struct":      true,
	"interface":   true,
	"enum":        true,
	"union":       true,
	"variable":    true,
	"member":      true,
	"field":       true,
	"constant":    true,
	"macro":       true,
	"module":      true,
	"namespace":   true,
	"package":     true,
	"typedef":     true,
	"property":    true,
	"constructor": true,
	"destructor":  true,
	"singleton":   true,
	"mixin":       true,
	"lambda":      true,
	"procedure":   true,
	"label":       true,
	"alias":       true,
	"trait":       true,
	"impl":        true,
}

// parseCtagsOutput parses the JSONL output of ctags, normalises paths through
// pathfilter.Relative (never filepath.Rel: invariant 4), filters to
// definitions only (ctags reports "unknown" for import aliases, which are
// references, not definitions, and data-format kinds like "object"/"string"
// for JSON keys), and sorts the result for deterministic output (section 2.1):
// name ascending, then file ascending, then line ascending.
func parseCtagsOutput(output []byte, repoPath string) ([]schema.SymbolEntry, error) {
	scanner := bufio.NewScanner(strings.NewReader(string(output)))

	// symMap accumulates definitions keyed by symbol name. It is a
	// construction aid only; emission happens from a sorted slice.
	symMap := make(map[string][]schema.SymbolLocation)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		var tag ctagsTag
		if err := json.Unmarshal([]byte(line), &tag); err != nil {
			continue // skip malformed lines rather than failing the whole stage
		}

		// Filter to source-code definitions only. "unknown" is what ctags
		// assigns to import aliases (references, not definitions). Kinds
		// like "object", "string", "array" come from data-format files
		// (JSON, YAML) and are not the "where is this function defined?"
		// answer the symbol index exists to provide.
		if !sourceKinds[tag.Kind] {
			continue
		}

		// ctags reports absolute paths; pathfilter.Relative strips the
		// repo prefix so the index carries paths relative to the scanned
		// tree. filepath.Rel would split on the running host's separator
		// and break cross-platform determinism (invariant 4).
		relPath := pathfilter.Relative(repoPath, tag.Path)

		symMap[tag.Name] = append(symMap[tag.Name], schema.SymbolLocation{
			File: relPath,
			Line: tag.Line,
			Kind: tag.Kind,
		})
	}

	if len(symMap) == 0 {
		return nil, nil
	}

	// Collect names, sort, emit from the sorted slice. Map iteration in
	// an emission path is how this project has already broken byte-identical
	// output (section 2.1).
	names := make([]string, 0, len(symMap))
	for name := range symMap {
		names = append(names, name)
	}
	sort.Strings(names)

	entries := make([]schema.SymbolEntry, 0, len(names))
	for _, name := range names {
		locs := symMap[name]
		// Sort definitions within a symbol: file ascending, then line
		// ascending. Ties on file must break on line or two definitions
		// in one file swap between runs.
		sort.Slice(locs, func(i, j int) bool {
			if locs[i].File != locs[j].File {
				return locs[i].File < locs[j].File
			}
			return locs[i].Line < locs[j].Line
		})
		entries = append(entries, schema.SymbolEntry{
			Name: name,
			Defs: locs,
		})
	}

	return entries, nil
}

// isUniversalCtags reports whether the binary is Universal Ctags rather than
// one of the other programs installed under the name ctags.
//
// Universal Ctags prints a version banner beginning "Universal Ctags";
// Exuberant Ctags prints "Exuberant Ctags". Asking is cheap -- ctags starts
// in milliseconds, unlike checkov, so this needs no version cache.
func isUniversalCtags(ctx context.Context, bin string) bool {
	out, err := exec.CommandContext(ctx, bin, "--version").Output()
	if err != nil {
		return false
	}
	return strings.Contains(string(out), "Universal Ctags")
}
