package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type TinkitConfig struct {
	Mode             string           `yaml:"mode"`
	Exclude          []string         `yaml:"exclude"`
	Stages           StagesConfig     `yaml:"stages"`
	CodeQL           CodeQLConfig     `yaml:"codeql"`
	Concurrency      ConcurrencyConfig `yaml:"concurrency"`
	Timeouts         TimeoutsConfig   `yaml:"timeouts"`
	Incremental      IncrementalConfig `yaml:"incremental"`
	CustomDetectors  []CustomDetector `yaml:"custom_detectors"`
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
	cfg := DefaultConfig()
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}

	if err := validateConfig(cfg); err != nil {
		return nil, err
	}

	return cfg, nil
}
