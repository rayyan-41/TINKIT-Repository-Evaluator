package adapters

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

type Adapter interface {
	Name() string
	Category() string
	IsApplicable(check *schema.TinkitCheck) bool
	Run(ctx context.Context, repoPath string, opts RunOptions) (*CategoryResult, error)
}

type RunOptions struct {
	ExcludePatterns []string
	// BinDir is the tool cache `tinkit init` populates (.tinkit/bin). Adapters
	// resolve their tool through it before falling back to PATH.
	BinDir string
	// StageTimeout is the budget for one stage, from timeouts.per_stage_seconds.
	// Zero means no limit.
	StageTimeout time.Duration
	// SecurityRules is the --config value for the SAST engine. Empty means
	// DefaultSecurityRules.
	SecurityRules string
	// CallGraphRules is the ruleset for call-graph extraction. Empty means the
	// stage cannot run: extraction reads from_function/to_function metadata
	// that only purpose-written rules carry.
	CallGraphRules string
	// Mode is the run's analysis depth: auto, fast or complete.
	Mode string
	// ToolVersions is the binary version of each tool, read from
	// tinkit.lock. An adapter needs it to write a reason a reader can act
	// on -- "checkov 3.3.9 has no docker_compose framework" names a fact
	// about a specific build, where "unsupported" names nothing. It is
	// passed in rather than probed because probing checkov costs about 21
	// seconds (see internal/tools/versioncache.go), and paying that on
	// every scan to fill in a string is the multiplicative cost section 4
	// of the agent guide warns about.
	ToolVersions map[string]string
}

// FastMode reports whether this run skips the whole-repository analysis
// engines. Section 5 defines fast as reduced analysis depth; in Tinkit that is
// the SAST and call-graph stages, which are the only ones whose cost scales
// with the size of the codebase rather than with the number of manifests,
// models or routes in it.
func (o RunOptions) FastMode() bool { return o.Mode == "fast" }

// Tool resolves the executable to invoke for a tool name.
//
// Every adapter used to shell out to the bare name, so the .tinkit/bin cache
// that init fills was never consulted: init and the adapters were two halves
// of a feature that had never been connected. A pinned binary in the cache now
// wins over whatever happens to be on PATH, which is also what the section 9
// determinism guarantee requires -- otherwise the lockfile describes one
// version while the scan silently runs another.
//
// PATH remains the fallback, so tools the user installed themselves (semgrep
// via pip, joern, codeql) still work.
func (o RunOptions) Tool(name string) string {
	if o.BinDir == "" {
		return name
	}

	candidate := filepath.Join(o.BinDir, name)
	if runtime.GOOS == "windows" {
		candidate += ".exe"
	}

	if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
		return candidate
	}
	return name
}

type CategoryResult struct {
	// Duration is filled in by the registry, not by adapters.
	Duration    time.Duration
	Category    string
	Status      schema.Status
	Reason      string
	Findings    []schema.Finding
	Endpoints   []schema.Endpoint
	Edges       []schema.CallEdge
	Commits     []schema.Commit
	Packages    []schema.Package
	Platforms   []string
	IaCFindings []schema.Finding
	Schemas     []schema.TableSchema
	EntryPoints []string
	// FileChurn carries the git_history adapter's per-file commit-count
	// ranking (schema.GitHistoryShard.FileChurn) from Run through to the
	// shard the scan writes; see git.go's rankFileChurn.
	FileChurn []schema.FileChurnEntry
	// Symbols carries the universal-ctags adapter's symbol definitions
	// from Run through to the index writer. Additive and omitempty: a
	// category that produces no symbols serialises with no symbols key
	// at all, so existing output stays byte-identical (section 2.1).
	Symbols []schema.SymbolEntry
	// DatasetVersion records the identity of the dataset or ruleset an
	// adapter used, so the manifest's tool_versions can carry it. The
	// security adapter fills this with either a sha256 digest of local
	// rule files or a marker that the ruleset was fetched over the
	// network and is therefore unpinned.
	//
	// DatasetTool names the tool the dataset belongs to, and must match
	// the tool's key in tinkit.lock. It exists because the first version
	// of this plumbing keyed tool_versions by the adapter's *category*,
	// which invented a tool named "security" carrying no binary version
	// and left the real opengrep entry with no ruleset identity at all --
	// the opposite of the section 2.1 provenance this field is for.
	DatasetVersion string
	DatasetTool    string
	// Coverage records whether the tool could read the inputs that were
	// present. An adapter populates this when the tool ran but could not
	// process some of the files the detector found -- compose files are
	// the motivating case, where checkov has no docker-compose framework.
	// Additive and omitempty: a category that reports none serialises
	// with no coverage key at all (section 2.1).
	Coverage *schema.Coverage
}

// commandFailureReason builds a diagnosable reason string from a failed tool
// invocation. exec.ExitError stringifies to just "exit status 127", which tells
// a user nothing; the tool's own stderr is what explains the failure.
func commandFailureReason(err error) string {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		stderr := strings.TrimSpace(string(exitErr.Stderr))
		if stderr != "" {
			// Tools can be verbose on the way down; the tail carries the cause.
			lines := strings.Split(stderr, "\n")
			if len(lines) > maxStderrLines {
				lines = lines[len(lines)-maxStderrLines:]
			}
			return err.Error() + ": " + strings.TrimSpace(strings.Join(lines, "\n"))
		}
	}
	return err.Error()
}

const maxStderrLines = 5

// Lookup resolves a tool to an executable path, reporting whether it is
// installed at all. The .tinkit/bin cache wins over PATH, for the same
// determinism reason as Tool.
func (o RunOptions) Lookup(name string) (string, bool) {
	if o.BinDir != "" {
		candidate := filepath.Join(o.BinDir, name)
		if runtime.GOOS == "windows" {
			candidate += ".exe"
		}
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, true
		}
	}
	if path, err := exec.LookPath(name); err == nil {
		return path, true
	}
	return name, false
}

// SkippedForMode reports a stage that a run's mode deliberately left out.
//
// It is not_applicable rather than failed for the same reason a missing tool
// is: the stage was never attempted. The reason names the mode, so nobody
// reads a fast run's empty security section as "this repo is clean".
func SkippedForMode(category, mode string) *CategoryResult {
	return &CategoryResult{
		Category: category,
		Status:   schema.StatusNotApplicable,
		Reason:   "skipped in " + mode + " mode; run with --mode complete to include it",
	}
}

// ToolNotInstalled reports a stage that could not run because its tool is
// absent from both the .tinkit/bin cache and PATH.
//
// This is deliberately not "failed". Section 8 makes a scan all-or-nothing: any
// failed stage aborts the run and writes no manifest. A tool the user was never
// able to install -- semgrep publishes no release binaries, so `tinkit init`
// prints instructions and moves on -- would therefore take down every scan on
// every repo, including the seven categories that worked. A stage whose
// precondition is unmet was never attempted, which is what not_applicable
// means (section 7.7), and the reason says exactly which tool is missing so
// nobody mistakes it for "this repo has no security surface".
func ToolNotInstalled(category, tool, installHint string) *CategoryResult {
	reason := tool + " is not installed"
	if installHint != "" {
		reason += "; " + installHint
	}
	return &CategoryResult{
		Category: category,
		Status:   schema.StatusNotApplicable,
		Reason:   reason,
	}
}
