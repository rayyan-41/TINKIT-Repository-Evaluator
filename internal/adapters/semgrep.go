package adapters

import (
	"context"
	"encoding/json"
	"os/exec"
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
	return ok && entry.Status != schema.StatusNotApplicable
}

func (a *SemgrepAdapter) Run(ctx context.Context, repoPath string, opts RunOptions) (*CategoryResult, error) {
	args := []string{"scan", "--json", "--config", "auto", "--quiet"}
	for _, excl := range opts.ExcludePatterns {
		args = append(args, "--exclude", excl)
	}
	args = append(args, repoPath)

	bin, installed := opts.Lookup("semgrep")
	if !installed {
		return ToolNotInstalled("security", "semgrep", tools.InstallHint("semgrep")), nil
	}

	cmd := exec.CommandContext(ctx, bin, args...)
	output, err := cmd.Output()
	if err != nil {
		return &CategoryResult{
			Category: "security",
			Status:   schema.StatusFailed,
			Reason:   commandFailureReason(err),
		}, nil
	}

	findings, err := parseSemgrepOutput(output)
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

func parseSemgrepOutput(output []byte) ([]schema.Finding, error) {
	var result semgrepResult
	if err := json.Unmarshal(output, &result); err != nil {
		return nil, err
	}

	var findings []schema.Finding
	for _, r := range result.Results {
		snippet := r.CheckID + "|" + r.Path
		severity := strings.ToLower(r.Extra.Severity)
		if severity == "" {
			severity = "warning"
		}

		cwe := r.Extra.Metadata.CWE
		if cwe == nil {
			cwe = []string{}
		}

		findings = append(findings, schema.Finding{
			ID:         schema.ComputeFindingID("security", "semgrep", r.CheckID, r.Path, snippet),
			SourceTool: "semgrep",
			RuleID:     r.CheckID,
			Severity:   severity,
			CWE:        cwe,
			File:       r.Path,
			LineStart:  r.Start.Line,
			LineEnd:    r.End.Line,
			Message:    r.Extra.Message,
		})
	}

	return findings, nil
}
