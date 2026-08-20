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
}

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
