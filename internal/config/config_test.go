package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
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

// TestParseConfig_UnknownTopLevelKey is the worked example from design doc §12.
// It previously asserted only that a hand-built ConfigError formatted itself
// correctly, which said nothing about whether an unknown key was ever detected
// — it was not. This loads the actual document.
func TestParseConfig_UnknownTopLevelKey(t *testing.T) {
	cfg, err := ParseConfig([]byte("mode: auto\nmoed: auto\n"))
	if err == nil {
		t.Fatalf("expected hard failure for unknown key, got config %+v", cfg)
	}

	var ce *ConfigError
	if !errors.As(err, &ce) {
		t.Fatalf("expected *ConfigError, got %T", err)
	}
	if ce.Kind != errUnknownKey {
		t.Errorf("expected kind %q, got %q", errUnknownKey, ce.Kind)
	}
	if ce.Key != "moed" {
		t.Errorf("expected key \"moed\", got %q", ce.Key)
	}
	if ce.Line != 2 {
		t.Errorf("expected line 2, got %d", ce.Line)
	}
	if ce.ExitCode() != ExitCodeConfigInvalid {
		t.Errorf("expected exit code %d, got %d", ExitCodeConfigInvalid, ce.ExitCode())
	}

	msg := ce.Error()
	for _, want := range []string{`Unknown key: "moed"`, "(line 2)", "Valid keys at this level:", "custom_detectors", "Config was not applied"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error output missing %q:\n%s", want, msg)
		}
	}
}

func TestParseConfig_UnknownNestedKey(t *testing.T) {
	yamlSrc := "stages:\n  security: true\n  secrets: true\n  scaa: true\n"
	_, err := ParseConfig([]byte(yamlSrc))
	if err == nil {
		t.Fatal("expected hard failure for unknown nested key")
	}

	var ce *ConfigError
	if !errors.As(err, &ce) {
		t.Fatalf("expected *ConfigError, got %T", err)
	}
	if ce.Key != "scaa" {
		t.Errorf("expected key \"scaa\", got %q", ce.Key)
	}
	if ce.Line != 4 {
		t.Errorf("expected line 4, got %d", ce.Line)
	}
	// The valid-key list must be the one for *this* level, not the top level.
	if !contains(ce.ValidKeys, "call_graph") {
		t.Errorf("expected stages keys, got %v", ce.ValidKeys)
	}
	if contains(ce.ValidKeys, "timeouts") {
		t.Errorf("top-level keys leaked into a nested error: %v", ce.ValidKeys)
	}
}

func TestParseConfig_UnknownCustomDetectorKey(t *testing.T) {
	yamlSrc := `
custom_detectors:
  - name: billing-domain
    category: api
    grep_pattern: "billing"
    match_type: filename_stem
    grep_patern: "typo"
`
	_, err := ParseConfig([]byte(yamlSrc))
	if err == nil {
		t.Fatal("expected hard failure for unknown key inside a custom detector")
	}
	var ce *ConfigError
	if !errors.As(err, &ce) {
		t.Fatalf("expected *ConfigError, got %T", err)
	}
	if ce.Key != "grep_patern" {
		t.Errorf("expected key \"grep_patern\", got %q", ce.Key)
	}
	if ce.Level != "custom_detectors[0]" {
		t.Errorf("expected level \"custom_detectors[0]\", got %q", ce.Level)
	}
}

// An invalid value and an unknown key are different failures. Reporting a bad
// value as an "unknown key", with the valid *values* listed under a "valid
// keys" heading, misleads whoever is reading the output.
func TestParseConfig_InvalidValue_IsNotReportedAsUnknownKey(t *testing.T) {
	_, err := ParseConfig([]byte("mode: turbo\n"))
	if err == nil {
		t.Fatal("expected hard failure for invalid mode")
	}
	var ce *ConfigError
	if !errors.As(err, &ce) {
		t.Fatalf("expected *ConfigError, got %T", err)
	}
	if ce.Kind != errInvalidValue {
		t.Errorf("expected kind %q, got %q", errInvalidValue, ce.Kind)
	}
	if ce.Value != "turbo" {
		t.Errorf("expected value \"turbo\", got %q", ce.Value)
	}
	if ce.Line != 1 {
		t.Errorf("expected line 1, got %d", ce.Line)
	}

	msg := ce.Error()
	if strings.Contains(msg, "Unknown key") {
		t.Errorf("invalid value reported as an unknown key:\n%s", msg)
	}
	if !strings.Contains(msg, "Valid values: auto, fast, complete") {
		t.Errorf("expected valid values listed:\n%s", msg)
	}
	if strings.Contains(msg, "Valid keys at this level: auto") {
		t.Errorf("valid values mislabelled as valid keys:\n%s", msg)
	}
}

// §12 permits "auto" or an explicit integer; the old validator rejected every
// integer, making the concurrency setting unusable.
func TestParseConfig_ConcurrencyAcceptsInteger(t *testing.T) {
	cfg, err := ParseConfig([]byte("concurrency:\n  max_parallel_stages: 8\n"))
	if err != nil {
		t.Fatalf("expected explicit integer to be accepted: %v", err)
	}
	if cfg.Concurrency.MaxParallelStages != "8" {
		t.Errorf("expected \"8\", got %q", cfg.Concurrency.MaxParallelStages)
	}
}

func TestParseConfig_ConcurrencyRejectsGarbage(t *testing.T) {
	_, err := ParseConfig([]byte("concurrency:\n  max_parallel_stages: lots\n"))
	if err == nil {
		t.Fatal("expected hard failure for non-numeric concurrency")
	}
}

func TestParseConfig_EmptyDocumentUsesDefaults(t *testing.T) {
	cfg, err := ParseConfig([]byte(""))
	if err != nil {
		t.Fatalf("empty config should be valid: %v", err)
	}
	if cfg.Mode != "auto" {
		t.Errorf("expected default mode, got %q", cfg.Mode)
	}
}

func TestLoadConfig_UnknownKeyPropagatesExitCode(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "tinkit.config")
	if err := os.WriteFile(p, []byte("moed: auto\n"), 0644); err != nil {
		t.Fatal(err)
	}

	_, err := LoadConfig(p)
	if err == nil {
		t.Fatal("expected hard failure loading a config with an unknown key")
	}

	// Commands wrap this with fmt.Errorf("loading config: %w", err); the exit
	// code must survive that wrapping.
	wrapped := fmt.Errorf("loading config: %w", err)
	var ce *ConfigError
	if !errors.As(wrapped, &ce) {
		t.Fatalf("ConfigError did not survive wrapping: %v", wrapped)
	}
	if ce.ExitCode() != ExitCodeConfigInvalid {
		t.Errorf("expected exit code %d, got %d", ExitCodeConfigInvalid, ce.ExitCode())
	}
}

// The incremental key was deleted because no engine code reads it — a setting
// that silently does nothing is the same class of defect as a category that
// silently returns empty. Setting it must now be a hard failure, exit 2.
func TestParseConfig_IncrementalKeyRejected(t *testing.T) {
	_, err := ParseConfig([]byte("incremental:\n  enabled: true\n"))
	if err == nil {
		t.Fatal("expected hard failure for removed incremental key")
	}
	var ce *ConfigError
	if !errors.As(err, &ce) {
		t.Fatalf("expected *ConfigError, got %T", err)
	}
	if ce.Kind != errUnknownKey {
		t.Errorf("expected kind %q, got %q", errUnknownKey, ce.Kind)
	}
	if ce.Key != "incremental" {
		t.Errorf("expected key \"incremental\", got %q", ce.Key)
	}
}
