package adapters

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

func TestTruffleHogAdapter_Properties(t *testing.T) {
	a := NewTruffleHogAdapter()
	if a.Name() != "trufflehog" {
		t.Errorf("expected trufflehog, got %q", a.Name())
	}
	if a.Category() != "secrets" {
		t.Errorf("expected secrets, got %q", a.Category())
	}
}

func TestTruffleHogAdapter_IsApplicable(t *testing.T) {
	a := NewTruffleHogAdapter()

	check := &schema.TinkitCheck{
		Applicability: map[string]schema.ApplicabilityEntry{
			"secrets": {Status: schema.ApplicableYes},
		},
	}
	if !a.IsApplicable(check) {
		t.Error("expected applicable when secrets is applicable")
	}

	check2 := &schema.TinkitCheck{
		Applicability: map[string]schema.ApplicabilityEntry{
			"secrets": {Status: schema.ApplicableNo},
		},
	}
	if a.IsApplicable(check2) {
		t.Error("expected not applicable when secrets is not_applicable")
	}
}

func TestParseTruffleHogOutput_NoSecrets(t *testing.T) {
	findings, err := parseTruffleHogOutput([]byte(""), ".")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(findings) != 0 {
		t.Errorf("expected 0 findings, got %d", len(findings))
	}
}

// The fixture is real `trufflehog filesystem --json` output over
// fixture-python-fastapi, reduced to the fields the parser reads so no raw
// secret value is carried in the repository.
func TestParseTruffleHogOutput_RealOutput(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "trufflehog_fastapi.jsonl"))
	if err != nil {
		t.Fatalf("reading fixture: %v", err)
	}

	repoPath := `D:\Code Repositories\_Github-Repository\TINKIT-Repository-Evaluator\fixtures\fixture-python-fastapi`
	findings, err := parseTruffleHogOutput(data, repoPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(findings) != 1 {
		t.Fatalf("expected 1 finding, got %d", len(findings))
	}

	f := findings[0]
	if f.File != "auth/routes.py" {
		t.Errorf("expected a repo-relative forward-slash path, got %q", f.File)
	}
	// The line number lives under SourceMetadata. The struct used to read it
	// from a top-level "Location" field TruffleHog has never emitted, so every
	// secret was reported at line 0.
	if f.LineStart != 30 {
		t.Errorf("expected line 30, got %d", f.LineStart)
	}
	// rule_id used to carry TruffleHog's numeric DetectorType enum.
	if f.RuleID != "AWS" {
		t.Errorf("expected the readable detector name, got %q", f.RuleID)
	}
	if f.Verified == nil || *f.Verified {
		t.Error("expected verified=false to be recorded, not dropped")
	}
}

func TestParseTruffleHogOutput_NeverCarriesRawSecret(t *testing.T) {
	// Section 6.3: secrets output is a location pointer, never the value.
	const secret = "AKIA3TQ7ZW9KXVBNMLP2"
	input := `{"SourceMetadata":{"Data":{"Filesystem":{"file":"config.py","line":5}}},` +
		`"DetectorType":2,"DetectorName":"AWS","Raw":"` + secret + `",` +
		`"RawV2":"` + secret + `:shhh","Redacted":"` + secret + `","Verified":false}`

	findings, err := parseTruffleHogOutput([]byte(input), ".")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(findings) != 1 {
		t.Fatalf("expected 1 finding, got %d", len(findings))
	}

	f := findings[0]
	for name, field := range map[string]string{
		"message": f.Message, "rule_id": f.RuleID, "file": f.File, "id": f.ID,
	} {
		if strings.Contains(field, secret) {
			t.Errorf("raw secret leaked into %s: %q", name, field)
		}
	}
	if f.File != "config.py" || f.LineStart != 5 {
		t.Errorf("expected config.py:5, got %s:%d", f.File, f.LineStart)
	}
}

func TestWriteExcludeFile(t *testing.T) {
	// --exclude-paths names a file of newline-separated regexes, not a
	// pattern. Passing the patterns straight through handed TruffleHog a
	// filename it could not open and the exclusions did nothing.
	path, cleanup, err := writeExcludeFile([]string{"vendor/", "*.min.js"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer cleanup()

	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading exclude file: %v", err)
	}
	lines := strings.Fields(string(body))
	if len(lines) != 2 {
		t.Fatalf("expected 2 regexes, got %d: %q", len(lines), body)
	}
	if strings.Contains(string(body), "*.min.js") {
		t.Error("expected the glob to be translated to a regex")
	}

	empty, _, err := writeExcludeFile(nil)
	if err != nil || empty != "" {
		t.Errorf("expected no file for no patterns, got %q (%v)", empty, err)
	}
}
