package adapters

import (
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
			"secrets": {Status: schema.StatusSucceeded},
		},
	}
	if !a.IsApplicable(check) {
		t.Error("expected applicable when secrets is succeeded")
	}

	check2 := &schema.TinkitCheck{
		Applicability: map[string]schema.ApplicabilityEntry{
			"secrets": {Status: schema.StatusNotApplicable},
		},
	}
	if a.IsApplicable(check2) {
		t.Error("expected not applicable when secrets is not_applicable")
	}
}

func TestParseTruffleHogOutput_NoSecrets(t *testing.T) {
	findings, err := parseTruffleHogOutput([]byte(""))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(findings) != 0 {
		t.Errorf("expected 0 findings, got %d", len(findings))
	}
}

func TestParseTruffleHogOutput_NoRawSecret(t *testing.T) {
	input := `{"SourceMetadata":{"Data":{"filesystem":{"file":"config.py"}}},"DetectorType":"ApiKey","Raw":"SECRET_VALUE_123","Verified":false,"Location":{"lineNumber":5}}`
	findings, err := parseTruffleHogOutput([]byte(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(findings) != 1 {
		t.Fatalf("expected 1 finding, got %d", len(findings))
	}
	if findings[0].Message == "SECRET_VALUE_123" {
		t.Error("CRITICAL: raw secret value leaked into finding message")
	}
	if findings[0].File != "config.py" {
		t.Errorf("expected file config.py, got %q", findings[0].File)
	}
}
