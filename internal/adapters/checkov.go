package adapters

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

type CheckovAdapter struct{}

func NewCheckovAdapter() *CheckovAdapter {
	return &CheckovAdapter{}
}

func (a *CheckovAdapter) Name() string {
	return "checkov"
}

func (a *CheckovAdapter) Category() string {
	return "platforms"
}

func (a *CheckovAdapter) IsApplicable(check *schema.TinkitCheck) bool {
	entry, ok := check.Applicability["platforms"]
	return ok && entry.Status != schema.StatusNotApplicable
}

func (a *CheckovAdapter) Run(ctx context.Context, repoPath string, opts RunOptions) (*CategoryResult, error) {
	cmd := exec.CommandContext(ctx, opts.Tool("checkov"), "-d", repoPath, "--output", "json", "--quiet")
	output, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			_ = exitErr
		}
	}

	platforms, findings, err := parseCheckovOutput(output)
	if err != nil {
		return &CategoryResult{
			Category: "platforms",
			Status:   schema.StatusFailed,
			Reason:   "parsing checkov output: " + err.Error(),
		}, nil
	}

	status := schema.StatusSucceededEmpty
	if len(findings) > 0 || len(platforms) > 0 {
		status = schema.StatusSucceeded
	}

	return &CategoryResult{
		Category:          "platforms",
		Status:            status,
		Platforms:         platforms,
		IaCFindings:       findings,
	}, nil
}

type checkovResult struct {
	PassChecks  []checkovCheck `json:"pass_checks"`
	FailChecks  []checkovCheck `json:"fail_checks"`
	SkipChecks  []checkovCheck `json:"skip_checks"`
}

type checkovCheck struct {
	CheckID      string `json:"check_id"`
	CheckResult  struct {
		Result string `json:"result"`
	} `json:"check_result"`
	FileAbsPath  string `json:"file_abs_path"`
	FilePath     string `json:"file_path"`
	Resource     string `json:"resource"`
	CheckName    string `json:"check_name"`
}

func parseCheckovOutput(output []byte) ([]string, []schema.Finding, error) {
	if len(output) == 0 {
		return nil, nil, nil
	}

	var result checkovResult
	if err := json.Unmarshal(output, &result); err != nil {
		return nil, nil, err
	}

	platforms := make(map[string]bool)
	var findings []schema.Finding

	for _, check := range result.FailChecks {
		file := check.FilePath
		if file == "" {
			file = check.FileAbsPath
		}

		platform := detectPlatform(file)
		if platform != "" {
			platforms[platform] = true
		}

		findings = append(findings, schema.Finding{
			ID:         schema.ComputeFindingID("platforms", "checkov", check.CheckID, file, check.Resource),
			SourceTool: "checkov",
			RuleID:     check.CheckID,
			Severity:   "medium",
			File:       file,
			LineStart:  0,
			LineEnd:    0,
			Message:    check.CheckName,
		})
	}

	var platformList []string
	for p := range platforms {
		platformList = append(platformList, p)
	}

	return platformList, findings, nil
}

func detectPlatform(file string) string {
	lower := strings.ToLower(file)
	if strings.HasSuffix(lower, ".tf") || strings.HasSuffix(lower, ".tfvars") {
		return "Terraform"
	}
	if strings.Contains(lower, "dockerfile") {
		return "Docker"
	}
	if strings.HasSuffix(lower, ".yaml") || strings.HasSuffix(lower, ".yml") {
		if strings.Contains(lower, "k8s") || strings.Contains(lower, "kubernetes") || strings.Contains(lower, "deploy") {
			return "Kubernetes"
		}
	}
	if strings.Contains(lower, "cloudformation") {
		return "CloudFormation"
	}
	return ""
}
