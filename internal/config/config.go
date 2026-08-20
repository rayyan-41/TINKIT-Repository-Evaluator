package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type TinkitConfig struct {
	Mode            string            `yaml:"mode"`
	Exclude         []string          `yaml:"exclude"`
	Stages          StagesConfig      `yaml:"stages"`
	Security        SecurityConfig    `yaml:"security"`
	CallGraph       CallGraphConfig   `yaml:"call_graph"`
	CodeQL          CodeQLConfig      `yaml:"codeql"`
	Concurrency     ConcurrencyConfig `yaml:"concurrency"`
	Timeouts        TimeoutsConfig    `yaml:"timeouts"`
	Incremental     IncrementalConfig `yaml:"incremental"`
	CustomDetectors []CustomDetector  `yaml:"custom_detectors"`
}

type StagesConfig struct {
	Security  bool `yaml:"security"`
	Secrets   bool `yaml:"secrets"`
	SCA       bool `yaml:"sca"`
	Platforms bool `yaml:"platforms"`
	DB        bool `yaml:"db"`
	API       bool `yaml:"api"`
	CallGraph bool `yaml:"call_graph"`
}

// SecurityConfig controls the SAST engine's ruleset.
type SecurityConfig struct {
	// Rules is passed to the engine's --config. "auto" resolves the community
	// ruleset over the network at scan time, which is convenient but not
	// pinned; a repo that needs reproducible security output points this at a
	// checked-in rules directory or a pinned git ref.
	Rules string `yaml:"rules"`
}

// CallGraphConfig points at the ruleset that produces call-graph edges.
type CallGraphConfig struct {
	// Rules is passed to the engine's --config. Call-graph extraction reads
	// from_function/to_function metadata that only purpose-written rules
	// carry, so unlike security.rules there is no useful default: with no
	// ruleset the stage reports not_applicable rather than running the engine
	// over the whole repository to find nothing.
	Rules string `yaml:"rules"`
}

type CodeQLConfig struct {
	Enabled bool `yaml:"enabled"`
}

type ConcurrencyConfig struct {
	MaxParallelStages string `yaml:"max_parallel_stages"`
}

type TimeoutsConfig struct {
	PerStageSeconds int `yaml:"per_stage_seconds"`
}

type IncrementalConfig struct {
	Enabled string `yaml:"enabled"`
}

type CustomDetector struct {
	Name        string `yaml:"name"`
	Category    string `yaml:"category"`
	GrepPattern string `yaml:"grep_pattern"`
	MatchType   string `yaml:"match_type"`
}

func LoadConfig(path string) (*TinkitConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultConfig(), nil
		}
		return nil, fmt.Errorf("reading config: %w", err)
	}

	cfg, err := ParseConfig(data)
	if err != nil {
		return nil, err
	}
	return cfg, nil
}

func ParseConfig(data []byte) (*TinkitConfig, error) {
	// Key validation runs against the raw document, before decoding: an unknown
	// key is invisible to yaml.Unmarshal, which simply drops it. Design doc §12
	// requires this be a hard failure, not a silent one, so that a config typo
	// can never produce a scan that quietly ignored half its settings.
	lines, err := validateKeys(data)
	if err != nil {
		return nil, err
	}

	cfg := DefaultConfig()
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, &ConfigError{Message: fmt.Sprintf("could not parse YAML: %v", err)}
	}

	if err := validateConfig(cfg, lines); err != nil {
		return nil, err
	}

	return cfg, nil
}
