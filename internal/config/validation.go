package config

import (
	"fmt"
	"strings"
)

type ConfigError struct {
	Key      string
	Location string
	ValidKeys []string
	Message  string
}

func (e *ConfigError) Error() string {
	var b strings.Builder
	b.WriteString("Error: invalid tinkit.config\n\n")
	if e.Key != "" {
		b.WriteString(fmt.Sprintf("  Unknown key: %q", e.Key))
		if e.Location != "" {
			b.WriteString(fmt.Sprintf(" (%s)", e.Location))
		}
		b.WriteString("\n")
	}
	if len(e.ValidKeys) > 0 {
		b.WriteString(fmt.Sprintf("  Valid keys at this level: %s\n", strings.Join(e.ValidKeys, ", ")))
	}
	if e.Message != "" {
		b.WriteString(fmt.Sprintf("\n  %s\n", e.Message))
	}
	b.WriteString("\nConfig was not applied. Fix tinkit.config and rerun.\n")
	return b.String()
}

func validateConfig(cfg *TinkitConfig) error {
	if cfg.Mode != "" && !contains(ValidModeValues, cfg.Mode) {
		return &ConfigError{
			Key:       "mode",
			Location:  "top level",
			ValidKeys: ValidModeValues,
			Message:   fmt.Sprintf("invalid mode value: %q", cfg.Mode),
		}
	}

	if cfg.Incremental.Enabled != "" && !contains(ValidIncrementalValues, cfg.Incremental.Enabled) {
		return &ConfigError{
			Key:       "incremental.enabled",
			Location:  "incremental",
			ValidKeys: ValidIncrementalValues,
			Message:   fmt.Sprintf("invalid incremental value: %q", cfg.Incremental.Enabled),
		}
	}

	if cfg.Concurrency.MaxParallelStages != "" && cfg.Concurrency.MaxParallelStages != "auto" {
		return &ConfigError{
			Key:       "concurrency.max_parallel_stages",
			Location:  "concurrency",
			ValidKeys: ValidConcurrencyValues,
			Message:   fmt.Sprintf("invalid concurrency value: %q (must be \"auto\" or omitted)", cfg.Concurrency.MaxParallelStages),
		}
	}

	for _, d := range cfg.CustomDetectors {
		if d.Name == "" {
			return &ConfigError{
				Message: "custom_detector must have a name",
			}
		}
		if d.Category == "" {
			return &ConfigError{
				Message: fmt.Sprintf("custom_detector %q must have a category", d.Name),
			}
		}
		if d.GrepPattern == "" {
			return &ConfigError{
				Message: fmt.Sprintf("custom_detector %q must have a grep_pattern", d.Name),
			}
		}
		if d.MatchType == "" {
			return &ConfigError{
				Message: fmt.Sprintf("custom_detector %q must have a match_type", d.Name),
			}
		}
	}

	return nil
}

func contains(slice []string, s string) bool {
	for _, v := range slice {
		if v == s {
			return true
		}
	}
	return false
}
