package rules

import (
	"testing"
)

func TestLoadAllRules(t *testing.T) {
	rules, err := LoadAllRules()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rules) == 0 {
		t.Fatal("expected at least one rule")
	}

	categories := make(map[string]bool)
	for _, r := range rules {
		categories[r.Category] = true
		if r.Name == "" {
			t.Error("rule has empty name")
		}
		if len(r.Signals) == 0 {
			t.Errorf("rule %q has no signals", r.Name)
		}
	}

	expectedCategories := []string{"language", "api", "db", "platforms", "sca", "layer_noun"}
	for _, cat := range expectedCategories {
		if !categories[cat] {
			t.Errorf("expected category %q not found", cat)
		}
	}
}

func TestLoadRulesFromFile(t *testing.T) {
	rules, err := LoadRulesFromFile("data/frameworks.yaml")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rules) == 0 {
		t.Fatal("expected framework rules")
	}

	found := false
	for _, r := range rules {
		if r.Name == "FastAPI" {
			found = true
			if r.Category != "api" {
				t.Errorf("expected FastAPI category 'api', got %q", r.Category)
			}
		}
	}
	if !found {
		t.Error("expected FastAPI rule not found")
	}
}
