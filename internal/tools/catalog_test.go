package tools

import (
	"testing"
)

func TestGetTool(t *testing.T) {
	tool, ok := GetTool("ripgrep")
	if !ok {
		t.Fatal("expected ripgrep to be in catalog")
	}
	if tool.Name != "ripgrep" {
		t.Errorf("expected ripgrep, got %q", tool.Name)
	}
	if tool.LatestVersion == "" {
		t.Error("expected version to be set")
	}
	if tool.License == "" {
		t.Error("expected license to be set")
	}
}

func TestGetTool_NotFound(t *testing.T) {
	_, ok := GetTool("nonexistent")
	if ok {
		t.Error("expected false for nonexistent tool")
	}
}

func TestGetRequiredTools(t *testing.T) {
	tools := GetRequiredTools()
	if len(tools) == 0 {
		t.Fatal("expected at least one required tool")
	}

	for _, name := range tools {
		if name == "codeql" {
			t.Error("codeql should not be in required tools")
		}
	}
}

func TestGetDownloadURL(t *testing.T) {
	tool, _ := GetTool("ripgrep")
	platform := Platform{OS: "linux", Arch: "amd64"}

	url := GetDownloadURL(tool, platform)
	if url == "" {
		t.Error("expected non-empty URL")
	}
	if !containsStr(url, "linux") {
		t.Errorf("expected URL to contain 'linux', got %q", url)
	}
	if !containsStr(url, "amd64") {
		t.Errorf("expected URL to contain 'amd64', got %q", url)
	}
}

func TestCodeQLRequiresLicense(t *testing.T) {
	tool, ok := GetTool("codeql")
	if !ok {
		t.Fatal("expected codeql to be in catalog")
	}
	if !tool.RequiresLicense {
		t.Error("expected codeql to require license")
	}
	if tool.LicenseWarning == "" {
		t.Error("expected license warning")
	}
}

func containsStr(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsSubstring(s, substr))
}

func containsSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
