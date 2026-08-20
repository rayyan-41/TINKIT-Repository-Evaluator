package adapters

import (
	"context"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/schema"
	"github.com/rayyan-41/Tinkit/internal/tools"
)

type SemgrepAdapter struct{}

func NewSemgrepAdapter() *SemgrepAdapter {
	return &SemgrepAdapter{}
}

func (a *SemgrepAdapter) Name() string {
	return "semgrep"
}

func (a *SemgrepAdapter) Category() string {
	return "security"
}

func (a *SemgrepAdapter) IsApplicable(check *schema.TinkitCheck) bool {
	entry, ok := check.Applicability["security"]
	return ok && entry.Status.ShouldRun()
}

func (a *SemgrepAdapter) Run(ctx context.Context, repoPath string, opts RunOptions) (*CategoryResult, error) {
	if opts.FastMode() {
		return SkippedForMode("security", opts.Mode), nil
	}

	bin, engine, installed := lookupSemgrepEngine(opts)
	if !installed {
		return ToolNotInstalled("security", "opengrep", tools.InstallHint("opengrep")), nil
	}

	cmd := exec.CommandContext(ctx, bin, semgrepScanArgs(repoPath, opts, opts.SecurityRules)...)
	output, err := cmd.Output()
	if err != nil {
		return &CategoryResult{
			Category: "security",
			Status:   schema.StatusFailed,
			Reason:   commandFailureReason(err),
		}, nil
	}

	findings, err := parseSemgrepOutput(output, repoPath, engine)
	if err != nil {
		return &CategoryResult{
			Category: "security",
			Status:   schema.StatusFailed,
			Reason:   "parsing semgrep output: " + err.Error(),
		}, nil
	}

	status := schema.StatusSucceededEmpty
	if len(findings) > 0 {
		status = schema.StatusSucceeded
	}

	return &CategoryResult{
		Category: "security",
		Status:   status,
		Findings: findings,
	}, nil
}

type semgrepResult struct {
	Results []struct {
		CheckID string `json:"check_id"`
		Path    string `json:"path"`
		Start   struct {
			Line int `json:"line"`
		} `json:"start"`
		End struct {
			Line int `json:"line"`
		} `json:"end"`
		Extra struct {
			Message  string `json:"message"`
			Severity string `json:"severity"`
			Metadata struct {
				CWE []string `json:"cwe"`
			} `json:"metadata"`
		} `json:"extra"`
	} `json:"results"`
}

func parseSemgrepOutput(output []byte, repoPath, sourceTool string) ([]schema.Finding, error) {
	var result semgrepResult
	if err := json.Unmarshal(output, &result); err != nil {
		return nil, err
	}

	var findings []schema.Finding
	for _, r := range result.Results {
		path := relativizeToolPath(repoPath, r.Path)
		snippet := r.CheckID + "|" + path
		severity := semgrepSeverity(r.Extra.Severity)

		cwe := r.Extra.Metadata.CWE
		if cwe == nil {
			cwe = []string{}
		}

		findings = append(findings, schema.Finding{
			ID:         schema.ComputeFindingID("security", "semgrep", r.CheckID, path, snippet),
			SourceTool: sourceTool,
			RuleID:     r.CheckID,
			Severity:   severity,
			CWE:        cwe,
			File:       path,
			LineStart:  r.Start.Line,
			LineEnd:    r.End.Line,
			Message:    r.Extra.Message,
		})
	}

	return findings, nil
}

// lookupSemgrepEngine resolves the SAST engine to run, preferring the one
// Tinkit installs.
//
// opengrep is the maintained open-source fork of Semgrep's OSS engine: same
// command line, same JSON. Semgrep itself publishes no release binaries and
// has no native Windows build at all, so it cannot be Tinkit's default without
// leaving two of eight categories permanently unavailable to a Windows user.
// A semgrep already on PATH is still honoured.
//
// The returned name is recorded as the finding's source_tool, so output says
// which engine actually produced it.
func lookupSemgrepEngine(opts RunOptions) (bin, engine string, installed bool) {
	for _, name := range []string{"opengrep", "semgrep"} {
		if path, ok := opts.Lookup(name); ok {
			return path, name, true
		}
	}
	return "", "opengrep", false
}

// semgrepScanArgs builds the shared command line for the security and
// call-graph stages.
func semgrepScanArgs(repoPath string, opts RunOptions, config string) []string {
	if config == "" {
		config = DefaultSecurityRules
	}
	args := []string{"scan", "--json", "--quiet", "--config", config}
	// --exclude takes a glob, which is the shape Tinkit's exclude patterns are
	// already in.
	for _, excl := range opts.ExcludePatterns {
		args = append(args, "--exclude", excl)
	}
	return append(args, repoPath)
}

// DefaultSecurityRules is the ruleset the SAST engine runs with when the config
// names none.
//
// "auto" resolves the community ruleset over the network at scan time, so the
// rules are not pinned and two runs a month apart can legitimately differ. That
// sits awkwardly with section 2.1, which is why security.rules is a config key:
// a repo that needs reproducible security output points it at a checked-in
// rules directory or a pinned git ref, and the manifest records whichever was
// used.
const DefaultSecurityRules = "auto"

// relativizeToolPath turns a tool's reported path into a repo-relative,
// forward-slash path.
//
// Tools invoked with an absolute repo path echo it back in every finding, so
// the output carried the scanning machine's directory layout -- which breaks
// section 2.1's determinism as surely as a timestamp would, and makes the paths
// useless to anyone reading the report on a different machine.
func relativizeToolPath(repoPath, reported string) string {
	if reported == "" {
		return ""
	}
	if rel, err := filepath.Rel(repoPath, reported); err == nil && !strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(rel)
	}
	return filepath.ToSlash(reported)
}

// semgrepSeverity maps the engine's ERROR/WARNING/INFO scale onto the
// high/medium/low bands the rest of Tinkit's output uses.
//
// It previously passed the raw value through lowercased, so a security finding
// read "error" while a dependency finding of comparable seriousness read
// "high" -- the same field meaning two different things depending on which
// stage produced it.
func semgrepSeverity(s string) string {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "ERROR", "CRITICAL":
		return "high"
	case "WARNING":
		return "medium"
	case "INFO":
		return "low"
	case "":
		return "unknown"
	default:
		return strings.ToLower(s)
	}
}
