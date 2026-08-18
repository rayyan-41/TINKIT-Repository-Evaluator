package adapters

import (
	"testing"
)

func TestSemgrepAdapter_Properties(t *testing.T) {
	a := NewSemgrepAdapter()
	if a.Name() != "semgrep" {
		t.Errorf("expected semgrep, got %q", a.Name())
	}
	if a.Category() != "security" {
		t.Errorf("expected security, got %q", a.Category())
	}
}

func TestParseSemgrepOutput(t *testing.T) {
	input := `{
		"results": [{
			"check_id": "python.flask.security.sqli",
			"path": "src/api/users.py",
			"start": {"line": 42},
			"end": {"line": 44},
			"extra": {
				"message": "SQL injection",
				"severity": "ERROR",
				"metadata": {"cwe": ["CWE-89"]}
			}
		}]
	}`
	findings, err := parseSemgrepOutput([]byte(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(findings) != 1 {
		t.Fatalf("expected 1 finding, got %d", len(findings))
	}
	if findings[0].RuleID != "python.flask.security.sqli" {
		t.Errorf("expected rule ID, got %q", findings[0].RuleID)
	}
	if findings[0].Severity != "error" {
		t.Errorf("expected error severity, got %q", findings[0].Severity)
	}
	if findings[0].ID == "" {
		t.Error("expected computed finding ID")
	}
}

func TestParseSemgrepOutput_Empty(t *testing.T) {
	findings, err := parseSemgrepOutput([]byte(`{"results":[]}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(findings) != 0 {
		t.Errorf("expected 0 findings, got %d", len(findings))
	}
}
