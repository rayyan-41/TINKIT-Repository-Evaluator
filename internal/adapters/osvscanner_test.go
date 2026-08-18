package adapters

import (
	"testing"
)

func TestOSVScannerAdapter_Properties(t *testing.T) {
	a := NewOSVScannerAdapter()
	if a.Name() != "osv-scanner" {
		t.Errorf("expected osv-scanner, got %q", a.Name())
	}
	if a.Category() != "dependencies" {
		t.Errorf("expected dependencies, got %q", a.Category())
	}
}

func TestParseOSVScannerOutput(t *testing.T) {
	input := `{
		"results": [{
			"source": {"path": "requirements.txt"},
			"packages": [{
				"package": {"name": "requests", "version": "2.28.0", "ecosystem": "PyPI"},
				"vulnerabilities": [{"id": "GHSA-1234", "severity": "high", "fixed": "2.31.0"}]
			}]
		}]
	}`
	packages, err := parseOSVScannerOutput([]byte(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(packages) != 1 {
		t.Fatalf("expected 1 package, got %d", len(packages))
	}
	if packages[0].Name != "requests" {
		t.Errorf("expected requests, got %q", packages[0].Name)
	}
	if len(packages[0].Vulnerabilities) != 1 {
		t.Fatalf("expected 1 vuln, got %d", len(packages[0].Vulnerabilities))
	}
	if packages[0].Vulnerabilities[0].FixedVersion != "2.31.0" {
		t.Errorf("expected fixed 2.31.0, got %q", packages[0].Vulnerabilities[0].FixedVersion)
	}
}

func TestParseOSVScannerOutput_Empty(t *testing.T) {
	packages, err := parseOSVScannerOutput([]byte(`{"results":[]}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(packages) != 0 {
		t.Errorf("expected 0 packages, got %d", len(packages))
	}
}
