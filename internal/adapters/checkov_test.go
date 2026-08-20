package adapters

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCheckovAdapter_Properties(t *testing.T) {
	a := NewCheckovAdapter()
	if a.Name() != "checkov" {
		t.Errorf("expected checkov, got %q", a.Name())
	}
	if a.Category() != "platforms" {
		t.Errorf("expected platforms, got %q", a.Category())
	}
}

func TestDetectPlatform(t *testing.T) {
	tests := []struct {
		file     string
		expected string
	}{
		{"main.tf", "Terraform"},
		{"variables.tfvars", "Terraform"},
		{"Dockerfile", "Docker"},
		{"k8s/deployment.yaml", "Kubernetes"},
		{"deploy/service.yml", "Kubernetes"},
		{"cfn-template.yaml", ""},
		{"app.py", ""},
	}

	for _, tt := range tests {
		got := detectPlatform(tt.file)
		if got != tt.expected {
			t.Errorf("detectPlatform(%q) = %q, want %q", tt.file, got, tt.expected)
		}
	}
}

func TestParseCheckovOutput_Empty(t *testing.T) {
	platforms, findings, err := parseCheckovOutput([]byte{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(platforms) != 0 || len(findings) != 0 {
		t.Error("expected empty results")
	}
}

// The two fixtures below are real `checkov --output json --quiet --compact`
// output, trimmed to a few checks. The previous parser was written against an
// imagined shape (pass_checks/fail_checks at the top level) and unit-tested
// against nothing at all, so it decoded an empty struct from every real scan
// and the platforms category always reported succeeded_empty.
func loadCheckovFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("reading fixture: %v", err)
	}
	return data
}

func TestParseCheckovOutput_RealTerraform(t *testing.T) {
	platforms, findings, err := parseCheckovOutput(loadCheckovFixture(t, "checkov_terraform.json"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(platforms) != 1 || platforms[0] != "Terraform" {
		t.Errorf("expected [Terraform], got %v", platforms)
	}
	if len(findings) != 3 {
		t.Fatalf("expected 3 findings, got %d", len(findings))
	}

	f := findings[0]
	if f.RuleID != "CKV_AWS_126" {
		t.Errorf("unexpected rule id %q", f.RuleID)
	}
	// checkov reports "\main.tf" on Windows; leaving the host separator and
	// leading slash in place breaks cross-platform determinism.
	if f.File != "main.tf" {
		t.Errorf("expected normalized path main.tf, got %q", f.File)
	}
	if f.LineStart != 14 || f.LineEnd != 21 {
		t.Errorf("expected lines 14-21, got %d-%d", f.LineStart, f.LineEnd)
	}
	if !strings.HasPrefix(f.Message, "aws_instance.web: ") {
		t.Errorf("expected the resource to lead the message, got %q", f.Message)
	}
	if f.Severity != "medium" {
		t.Errorf("expected medium when checkov reports null severity, got %q", f.Severity)
	}
	if f.SourceTool != "checkov" {
		t.Errorf("unexpected source tool %q", f.SourceTool)
	}
	if f.ID == "" {
		t.Error("expected a computed finding id")
	}
}

func TestParseCheckovOutput_MultiFramework(t *testing.T) {
	// With more than one framework in the tree checkov emits a JSON array of
	// per-framework reports rather than a single object.
	platforms, findings, err := parseCheckovOutput(loadCheckovFixture(t, "checkov_multiframework.json"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []string{"Docker", "Terraform"}
	if !reflect.DeepEqual(platforms, want) {
		t.Errorf("expected %v (sorted), got %v", want, platforms)
	}
	if len(findings) != 4 {
		t.Fatalf("expected 4 findings across both frameworks, got %d", len(findings))
	}

	// The dockerfile runner reports forward slashes, the terraform runner
	// backslashes; both must land on the same normalized form.
	for _, f := range findings {
		if strings.ContainsAny(f.File, "\\") || strings.HasPrefix(f.File, "/") {
			t.Errorf("unnormalized path %q", f.File)
		}
	}
}

func TestPlatformForCheckType(t *testing.T) {
	cases := map[string]string{
		"terraform":      "Terraform",
		"terraform_plan": "Terraform",
		"dockerfile":     "Docker",
		"kubernetes":     "Kubernetes",
		"helm":           "Kubernetes",
		"cloudformation": "CloudFormation",
		"github_actions": "CI/CD",
		// Reported by Tinkit's own secrets and dependencies categories.
		"secrets":     "",
		"sca_package": "",
		"unknown":     "",
	}
	for checkType, want := range cases {
		if got := platformForCheckType(checkType); got != want {
			t.Errorf("platformForCheckType(%q) = %q, want %q", checkType, got, want)
		}
	}
}
