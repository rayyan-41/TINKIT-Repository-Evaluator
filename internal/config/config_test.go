package config

import (
	"strings"
	"testing"
)

func TestLoadConfig_MissingFile_ReturnsDefaults(t *testing.T) {
	cfg, err := LoadConfig("/nonexistent/tinkit.config")
	if err != nil {
		t.Fatalf("expected no error for missing file, got: %v", err)
	}
	if cfg.Mode != "auto" {
		t.Errorf("expected default mode 'auto', got %q", cfg.Mode)
	}
	if !cfg.Stages.Security {
		t.Error("expected security stage enabled by default")
	}
	if cfg.Timeouts.PerStageSeconds != 600 {
		t.Errorf("expected default timeout 600, got %d", cfg.Timeouts.PerStageSeconds)
	}
}

func TestParseConfig_ValidYAML(t *testing.T) {
	yaml := `
mode: fast
stages:
  security: false
  secrets: true
timeouts:
  per_stage_seconds: 300
`
	cfg, err := ParseConfig([]byte(yaml))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Mode != "fast" {
		t.Errorf("expected mode 'fast', got %q", cfg.Mode)
	}
	if cfg.Stages.Security {
		t.Error("expected security disabled")
	}
	if cfg.Timeouts.PerStageSeconds != 300 {
		t.Errorf("expected timeout 300, got %d", cfg.Timeouts.PerStageSeconds)
	}
}

func TestParseConfig_InvalidMode(t *testing.T) {
	yaml := `mode: turbo`
	_, err := ParseConfig([]byte(yaml))
	if err == nil {
		t.Fatal("expected error for invalid mode")
	}
	if !strings.Contains(err.Error(), "mode") {
		t.Errorf("error should mention 'mode': %v", err)
	}
}

func TestParseConfig_CustomDetectors(t *testing.T) {
	yaml := `
custom_detectors:
  - name: billing-domain
    category: api
    grep_pattern: "billing|invoice"
    match_type: filename_stem
`
	cfg, err := ParseConfig([]byte(yaml))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cfg.CustomDetectors) != 1 {
		t.Fatalf("expected 1 custom detector, got %d", len(cfg.CustomDetectors))
	}
	if cfg.CustomDetectors[0].Name != "billing-domain" {
		t.Errorf("expected detector name 'billing-domain', got %q", cfg.CustomDetectors[0].Name)
	}
}

func TestParseConfig_CustomDetector_MissingName(t *testing.T) {
	yaml := `
custom_detectors:
  - category: api
    grep_pattern: "billing"
    match_type: filename_stem
`
	_, err := ParseConfig([]byte(yaml))
	if err == nil {
		t.Fatal("expected error for missing detector name")
	}
	if !strings.Contains(err.Error(), "name") {
		t.Errorf("error should mention 'name': %v", err)
	}
}

func TestConfigError_Format(t *testing.T) {
	e := &ConfigError{
		Key:       "moed",
		Location:  "line 2",
		ValidKeys: ValidTopLevelKeys,
	}
	msg := e.Error()
	if !strings.Contains(msg, "moed") {
		t.Error("error should contain the invalid key")
	}
	if !strings.Contains(msg, "Config was not applied") {
		t.Error("error should contain 'Config was not applied'")
	}
}
