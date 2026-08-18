package adapters

import (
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
