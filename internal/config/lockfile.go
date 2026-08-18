package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type TinkitLock struct {
	LockSchemaVersion string                  `yaml:"lock_schema_version"`
	TinkitCLIVersion  string                  `yaml:"tinkit_cli_version"`
	Tools             map[string]ToolEntry    `yaml:"tools"`
}

type ToolEntry struct {
	BinaryVersion  string            `yaml:"binary_version"`
	DatasetVersion string            `yaml:"dataset_version,omitempty"`
	Enabled        *bool             `yaml:"enabled,omitempty"`
	Grammars       map[string]string `yaml:"grammars,omitempty"`
}

func LoadLock(path string) (*TinkitLock, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading lockfile: %w", err)
	}

	lock := &TinkitLock{}
	if err := yaml.Unmarshal(data, lock); err != nil {
		return nil, fmt.Errorf("parsing lockfile: %w", err)
	}

	return lock, nil
}
