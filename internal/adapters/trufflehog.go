package adapters

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/schema"
	"github.com/rayyan-41/Tinkit/internal/tools"
)

type TruffleHogAdapter struct{}

func NewTruffleHogAdapter() *TruffleHogAdapter {
	return &TruffleHogAdapter{}
}

func (a *TruffleHogAdapter) Name() string {
	return "trufflehog"
}

func (a *TruffleHogAdapter) Category() string {
	return "secrets"
}

func (a *TruffleHogAdapter) IsApplicable(check *schema.TinkitCheck) bool {
	entry, ok := check.Applicability["secrets"]
	return ok && entry.Status != schema.StatusNotApplicable
}

func (a *TruffleHogAdapter) Run(ctx context.Context, repoPath string, opts RunOptions) (*CategoryResult, error) {
	bin, installed := opts.Lookup("trufflehog")
	if !installed {
		return ToolNotInstalled("secrets", "trufflehog", tools.InstallHint("trufflehog")), nil
	}

	cmd := exec.CommandContext(ctx, bin, "filesystem", "--json", repoPath)
	output, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
			return &CategoryResult{
				Category: "secrets",
				Status:   schema.StatusSucceededEmpty,
			}, nil
		}
		return &CategoryResult{
			Category: "secrets",
			Status:   schema.StatusFailed,
			Reason:   err.Error(),
		}, nil
	}

	findings, err := parseTruffleHogOutput(output)
	if err != nil {
		return &CategoryResult{
			Category: "secrets",
			Status:   schema.StatusFailed,
			Reason:   "parsing trufflehog output: " + err.Error(),
		}, nil
	}

	status := schema.StatusSucceededEmpty
	if len(findings) > 0 {
		status = schema.StatusSucceeded
	}

	return &CategoryResult{
		Category: "secrets",
		Status:   status,
		Findings: findings,
	}, nil
}

type truffleHogResult struct {
	SourceMetadata struct {
		Data struct {
			Filesystem struct {
				File string `json:"file"`
			} `json:"filesystem"`
		} `json:"Data"`
	} `json:"SourceMetadata"`
	DetectorType string `json:"DetectorType"`
	Raw          string `json:"Raw"`
	Verified     bool   `json:"Verified"`
	Location     struct {
		LineNumber int `json:"lineNumber"`
	} `json:"Location"`
}

func parseTruffleHogOutput(output []byte) ([]schema.Finding, error) {
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	var findings []schema.Finding

	for _, line := range lines {
		if line == "" {
			continue
		}

		var result truffleHogResult
		if err := json.Unmarshal([]byte(line), &result); err != nil {
			continue
		}

		// CRITICAL: Never include the raw secret value in findings.
		// Per §6.3: output is location pointer only.
		file := result.SourceMetadata.Data.Filesystem.File
		lineNum := result.Location.LineNumber

		verified := result.Verified

		findings = append(findings, schema.Finding{
			ID:         schema.ComputeFindingID("secrets", "trufflehog", result.DetectorType, file, "secret_detected"),
			SourceTool: "trufflehog",
			RuleID:     result.DetectorType,
			File:       file,
			LineStart:  lineNum,
			LineEnd:    lineNum,
			Message:    "potential secret detected (" + result.DetectorType + ")",
			Verified:   &verified,
		})
	}

	return findings, nil
}
