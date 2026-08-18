package rules

import (
	"embed"
	"fmt"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

//go:embed data/*.yaml
var RuleData embed.FS

func LoadAllRules() ([]DetectorRule, error) {
	entries, err := RuleData.ReadDir("data")
	if err != nil {
		return nil, fmt.Errorf("reading embedded rules dir: %w", err)
	}

	var all []DetectorRule
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".yaml" {
			continue
		}
		rules, err := LoadRulesFromFile("data/" + entry.Name())
		if err != nil {
			return nil, fmt.Errorf("loading %s: %w", entry.Name(), err)
		}
		all = append(all, rules...)
	}
	return all, nil
}

func LoadRulesFromFile(path string) ([]DetectorRule, error) {
	data, err := RuleData.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}

	var rules []DetectorRule
	if err := yaml.Unmarshal(data, &rules); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", path, err)
	}

	return rules, nil
}
