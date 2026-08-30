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
	platforms, findings, reports, err := parseCheckovOutput([]byte{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(platforms) != 0 || len(findings) != 0 || len(reports) != 0 {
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
	platforms, findings, _, err := parseCheckovOutput(loadCheckovFixture(t, "checkov_terraform.json"))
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
	platforms, findings, _, err := parseCheckovOutput(loadCheckovFixture(t, "checkov_multiframework.json"))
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

// buildCheckovCoverage must report compose files as inputs_skipped when
// checkov returned no findings. The reason must name the tool and its
// version -- "unsupported" alone is not a reason.
func TestBuildCheckovCoverage_ComposeSkipped(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "compose.yml"), []byte("services:\n  web:\n    image: nginx\n"), 0644)

	// checkov returned empty reports (no findings, no platforms).
	reports := []checkovReport{}

	// The version comes from the lockfile through RunOptions, not from
	// probing the binary.
	coverage := buildCheckovCoverage(dir, reports, RunOptions{ToolVersions: map[string]string{"checkov": "3.3.9"}})
	if coverage == nil {
		t.Fatal("expected coverage for compose-only repo")
	}
	if len(coverage.InputsPresent) != 1 || coverage.InputsPresent[0] != "compose.yml" {
		t.Errorf("expected [compose.yml] in inputs_present, got %v", coverage.InputsPresent)
	}
	if len(coverage.InputsAnalyzed) != 0 {
		t.Errorf("expected empty inputs_analyzed, got %v", coverage.InputsAnalyzed)
	}
	if len(coverage.InputsSkipped) != 1 {
		t.Fatalf("expected 1 skipped input, got %d", len(coverage.InputsSkipped))
	}
	if coverage.InputsSkipped[0].Path != "compose.yml" {
		t.Errorf("expected compose.yml in inputs_skipped, got %q", coverage.InputsSkipped[0].Path)
	}
	if !strings.Contains(coverage.InputsSkipped[0].Reason, "checkov") {
		t.Errorf("reason should name checkov, got %q", coverage.InputsSkipped[0].Reason)
	}
	if !strings.Contains(coverage.InputsSkipped[0].Reason, "docker_compose") {
		t.Errorf("reason should mention docker_compose framework, got %q", coverage.InputsSkipped[0].Reason)
	}
}

// buildCheckovCoverage must return nil when there are no IaC files.
func TestBuildCheckovCoverage_NoIaCFiles(t *testing.T) {
	dir := t.TempDir()
	reports := []checkovReport{}
	coverage := buildCheckovCoverage(dir, reports, RunOptions{ToolVersions: map[string]string{"checkov": "3.3.9"}})
	if coverage != nil {
		t.Errorf("expected nil coverage when no IaC files, got %+v", coverage)
	}
}

// buildCheckovCoverage must return nil when checkov analyzed all IaC files.
func TestBuildCheckovCoverage_AllAnalyzed(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "main.tf"), []byte("resource \"aws_instance\" \"web\" {}"), 0644)

	// checkov reported on main.tf.
	reports := []checkovReport{
		{
			CheckType: "terraform",
			Results: struct {
				FailedChecks  []checkovCheck `json:"failed_checks"`
				PassedChecks  []checkovCheck `json:"passed_checks"`
				SkippedChecks []checkovCheck `json:"skipped_checks"`
			}{
				PassedChecks: []checkovCheck{
					{FilePath: "main.tf"},
				},
			},
		},
	}
	coverage := buildCheckovCoverage(dir, reports, RunOptions{ToolVersions: map[string]string{"checkov": "3.3.9"}})
	if coverage != nil {
		t.Errorf("expected nil coverage when all files analyzed, got %+v", coverage)
	}
}

// Coverage lists must sort deterministically regardless of discovery order.
func TestBuildCheckovCoverage_SortedPaths(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "z_dir"), 0o755)
	os.MkdirAll(filepath.Join(dir, "a_dir"), 0o755)
	os.WriteFile(filepath.Join(dir, "z_dir", "compose.yml"), []byte("services:\n  web:\n    image: nginx\n"), 0644)
	os.WriteFile(filepath.Join(dir, "a_dir", "compose.yml"), []byte("services:\n  db:\n    image: postgres\n"), 0644)

	reports := []checkovReport{}
	coverage := buildCheckovCoverage(dir, reports, RunOptions{ToolVersions: map[string]string{"checkov": "3.3.9"}})
	if coverage == nil {
		t.Fatal("expected coverage")
	}
	if len(coverage.InputsPresent) != 2 {
		t.Fatalf("expected 2 inputs, got %d", len(coverage.InputsPresent))
	}
	if coverage.InputsPresent[0] >= coverage.InputsPresent[1] {
		t.Errorf("inputs_present not sorted: %v", coverage.InputsPresent)
	}
	if coverage.InputsSkipped[0].Path >= coverage.InputsSkipped[1].Path {
		t.Errorf("inputs_skipped not sorted by path: %v", coverage.InputsSkipped)
	}
}

// A skipped input that is not a compose file must not be given the compose
// reason. The first version of skipReason gave every skipped input the
// docker_compose explanation, so a .tf file checkov happened not to report
// on was labelled with a cause that had nothing to do with it. A fabricated
// reason is worse than a vague one: coverage is only worth emitting if a
// reader can trust what it says.
func TestSkipReasonIsPerFile(t *testing.T) {
	cases := []struct {
		path        string
		wantCompose bool
	}{
		{"compose.yml", true},
		{"compose.yaml", true},
		{"docker-compose.yml", true},
		{"deploy/docker-compose.yaml", true},
		{"main.tf", false},
		{"infra/variables.tfvars", false},
		{"Dockerfile", false},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			got := skipReason(tc.path, "3.3.9")
			if !strings.Contains(got, "checkov 3.3.9") {
				t.Errorf("reason must name the tool and version, got %q", got)
			}
			isCompose := strings.Contains(got, "docker_compose")
			if isCompose != tc.wantCompose {
				t.Errorf("skipReason(%q) = %q; compose explanation = %v, want %v",
					tc.path, got, isCompose, tc.wantCompose)
			}
		})
	}
}

// Coverage must be reported even when checkov found something. The first
// version computed it only on succeeded_empty, which hid the gap in the
// commonest shape of all: a Dockerfile checkov reads next to a compose.yml
// it cannot, where the Dockerfile's findings make the status succeeded and
// the unread compose file disappears from the output entirely.
func TestBuildCheckovCoverage_MixedRepo(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM alpine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "compose.yml"), []byte("services:\n  web:\n    image: nginx\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reports := []checkovReport{
		{
			CheckType: "dockerfile",
			Results: struct {
				FailedChecks  []checkovCheck `json:"failed_checks"`
				PassedChecks  []checkovCheck `json:"passed_checks"`
				SkippedChecks []checkovCheck `json:"skipped_checks"`
			}{
				FailedChecks: []checkovCheck{{FilePath: "Dockerfile"}},
			},
		},
	}
	cov := buildCheckovCoverage(dir, reports, RunOptions{ToolVersions: map[string]string{"checkov": "3.3.9"}})
	if cov == nil {
		t.Fatal("expected coverage on a repo checkov only partly read")
	}
	if len(cov.InputsAnalyzed) != 1 || cov.InputsAnalyzed[0] != "Dockerfile" {
		t.Errorf("inputs_analyzed = %v, want [Dockerfile]", cov.InputsAnalyzed)
	}
	if len(cov.InputsSkipped) != 1 || cov.InputsSkipped[0].Path != "compose.yml" {
		t.Fatalf("inputs_skipped = %+v, want compose.yml only", cov.InputsSkipped)
	}
	if !strings.Contains(cov.InputsSkipped[0].Reason, "docker_compose") {
		t.Errorf("compose file should carry the docker_compose reason, got %q", cov.InputsSkipped[0].Reason)
	}
}
