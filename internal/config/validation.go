package config

import (
	"fmt"
	"strings"
)

const (
	errUnknownKey   = "unknown_key"
	errInvalidValue = "invalid_value"
)

// ExitCodeConfigInvalid is the exit code design doc §5 assigns to an invalid
// config or lockfile.
const ExitCodeConfigInvalid = 2

// ConfigError is the structured hard-failure described in design doc §12.
//
// Tinkit never guesses at what the user meant — no fuzzy or semantic matching
// lives here. Instead the error carries everything a human or an orchestrating
// agent needs to correct the file themselves: what was wrong, where it was, and
// what would have been accepted in its place.
type ConfigError struct {
	// Kind is errUnknownKey or errInvalidValue. An unknown key and a bad value
	// are different failures and must not be reported with the same wording:
	// echoing valid *values* under a "valid keys" heading actively misleads.
	Kind string
	// Key is the offending key, dotted from the document root.
	Key string
	// Value is the rejected value, for errInvalidValue.
	Value string
	// Line is the 1-based source line, or 0 if unknown.
	Line int
	// Level names the nesting level, for unknown-key errors ("top level",
	// "stages", "custom_detectors[0]").
	Level string
	// ValidKeys is the complete set accepted at Level.
	ValidKeys []string
	// ValidValues is the complete set accepted for Key.
	ValidValues []string
	// Message carries any failure that is neither of the two structured kinds.
	Message string
}

func (e *ConfigError) Error() string {
	var b strings.Builder
	b.WriteString("Error: invalid tinkit.config\n\n")

	switch e.Kind {
	case errUnknownKey:
		b.WriteString(fmt.Sprintf("  Unknown key: %q%s\n", e.Key, e.location()))
		if e.Level != "" {
			b.WriteString(fmt.Sprintf("  Level: %s\n", e.Level))
		}
		if len(e.ValidKeys) > 0 {
			b.WriteString(fmt.Sprintf("  Valid keys at this level: %s\n", strings.Join(e.ValidKeys, ", ")))
		}

	case errInvalidValue:
		b.WriteString(fmt.Sprintf("  Invalid value for %q: %q%s\n", e.Key, e.Value, e.location()))
		if len(e.ValidValues) > 0 {
			b.WriteString(fmt.Sprintf("  Valid values: %s\n", strings.Join(e.ValidValues, ", ")))
		}

	default:
		if e.Key != "" {
			b.WriteString(fmt.Sprintf("  Key: %q%s\n", e.Key, e.location()))
		}
	}

	if e.Message != "" {
		b.WriteString(fmt.Sprintf("\n  %s\n", e.Message))
	}

	b.WriteString("\nConfig was not applied. Fix tinkit.config and rerun.\n")
	return b.String()
}

func (e *ConfigError) location() string {
	if e.Line > 0 {
		return fmt.Sprintf(" (line %d)", e.Line)
	}
	return ""
}

// ExitCode lets the CLI map this failure to design doc §5's exit code 2 without
// the command layer needing to know the concrete error type.
func (e *ConfigError) ExitCode() int { return ExitCodeConfigInvalid }

func validateConfig(cfg *TinkitConfig, lines keyLines) error {
	if cfg.Mode != "" && !contains(ValidModeValues, cfg.Mode) {
		return &ConfigError{
			Kind:        errInvalidValue,
			Key:         "mode",
			Value:       cfg.Mode,
			Line:        lines.lineOf("mode"),
			ValidValues: ValidModeValues,
		}
	}

	if cfg.Incremental.Enabled != "" && !contains(ValidIncrementalValues, cfg.Incremental.Enabled) {
		return &ConfigError{
			Kind:        errInvalidValue,
			Key:         "incremental.enabled",
			Value:       cfg.Incremental.Enabled,
			Line:        lines.lineOf("incremental.enabled"),
			ValidValues: ValidIncrementalValues,
		}
	}

	// §12 permits "auto" or an explicit integer here.
	if cfg.Concurrency.MaxParallelStages != "" && cfg.Concurrency.MaxParallelStages != "auto" {
		n, err := parsePositiveInt(cfg.Concurrency.MaxParallelStages)
		if err != nil || n < 1 {
			return &ConfigError{
				Kind:        errInvalidValue,
				Key:         "concurrency.max_parallel_stages",
				Value:       cfg.Concurrency.MaxParallelStages,
				Line:        lines.lineOf("concurrency.max_parallel_stages"),
				ValidValues: ValidConcurrencyValues,
				Message:     `must be "auto" or a positive integer`,
			}
		}
	}

	if cfg.Timeouts.PerStageSeconds < 0 {
		return &ConfigError{
			Kind:    errInvalidValue,
			Key:     "timeouts.per_stage_seconds",
			Value:   fmt.Sprintf("%d", cfg.Timeouts.PerStageSeconds),
			Line:    lines.lineOf("timeouts.per_stage_seconds"),
			Message: "must be a non-negative number of seconds",
		}
	}

	for i, d := range cfg.CustomDetectors {
		prefix := fmt.Sprintf("custom_detectors[%d]", i)
		for _, req := range []struct {
			field string
			value string
		}{
			{"name", d.Name},
			{"category", d.Category},
			{"grep_pattern", d.GrepPattern},
			{"match_type", d.MatchType},
		} {
			if req.value == "" {
				return &ConfigError{
					Kind:    errInvalidValue,
					Key:     prefix + "." + req.field,
					Line:    lines.lineOf(prefix + "." + req.field),
					Message: fmt.Sprintf("custom detector %d is missing a %s", i, req.field),
				}
			}
		}

		if !contains(ValidMatchTypeValues, d.MatchType) {
			return &ConfigError{
				Kind:        errInvalidValue,
				Key:         prefix + ".match_type",
				Value:       d.MatchType,
				Line:        lines.lineOf(prefix + ".match_type"),
				ValidValues: ValidMatchTypeValues,
			}
		}
	}

	return nil
}

func parsePositiveInt(s string) (int, error) {
	n := 0
	if s == "" {
		return 0, fmt.Errorf("empty")
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("not a number: %q", s)
		}
		n = n*10 + int(c-'0')
	}
	return n, nil
}

func contains(slice []string, s string) bool {
	for _, v := range slice {
		if v == s {
			return true
		}
	}
	return false
}
