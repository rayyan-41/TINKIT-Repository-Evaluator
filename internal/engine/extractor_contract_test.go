package engine

import (
	"fmt"
	"sort"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/adapters"
	"github.com/rayyan-41/Tinkit/internal/engine/detector/rules"
)

// TestExtractorRegistryContract asserts that the single registry in
// internal/adapters stays in sync with the embedded detector rules. Before
// this test existed, check.go's isORM/isWebFramework and the adapter dispatch
// switches were two unrelated lists that drifted apart four times. The registry
// is the single source of truth; this test is the lock on the door.
//
// Both directions are checked:
//  1. Every rule with category "db" or "api" must resolve to a registry entry,
//     so a new detector rule without extraction logic is a build failure rather
//     than a silent lie to the user.
//  2. Every registry entry must name a rule that exists in the embedded YAML,
//     so a renamed rule breaks the build instead of silently disabling an
//     extractor.
func TestExtractorRegistryContract(t *testing.T) {
	allRules, err := rules.LoadAllRules()
	if err != nil {
		t.Fatalf("loading detector rules: %v", err)
	}

	// Collect the set of db/api rule names from the embedded YAML.
	ruleNames := make(map[string]string) // rule name -> source file
	for _, r := range allRules {
		if r.Category == "db" || r.Category == "api" {
			ruleNames[r.Name] = r.Category
		}
	}

	// Direction 1: every db/api rule must have a registry entry.
	for name, cat := range ruleNames {
		if !adapters.RuleExists(name) {
			t.Errorf("rule %q (category %q) has no entry in the extractor registry; "+
				"the rule promises analysis the scan cannot deliver. "+
				"Fix: build the extractor for %q, or delete the rule from the YAML.",
				name, cat, name)
		}
	}

	// Direction 2: every registry entry must name a rule that exists.
	for _, e := range adapters.ExtractorRegistry {
		if _, ok := ruleNames[e.Rule]; !ok {
			t.Errorf("registry entry %q (category %q, kind %q) names a rule that does not exist in the embedded YAML; "+
				"a renamed rule must break the build, not silently disable the extractor. "+
				"Fix: update the registry entry to match the rule's current name, or remove the entry.",
				e.Rule, e.Category, e.Kind)
		}
	}

	// Sanity: the registry is non-empty and covers both categories.
	dbCount, apiCount := 0, 0
	for _, e := range adapters.ExtractorRegistry {
		switch e.Category {
		case "db":
			dbCount++
		case "api":
			apiCount++
		}
	}
	if dbCount == 0 {
		t.Error("registry has no db entries")
	}
	if apiCount == 0 {
		t.Error("registry has no api entries")
	}

	// Verify the registry is sorted by Rule for stable test output.
	sorted := make([]string, len(adapters.ExtractorRegistry))
	for i, e := range adapters.ExtractorRegistry {
		sorted[i] = e.Rule
	}
	if !sort.StringsAreSorted(sorted) {
		t.Error("registry is not sorted by Rule; sort it for deterministic iteration")
	}

	fmt.Printf("contract: %d rules checked, %d registry entries verified (%d db, %d api)\n",
		len(ruleNames), len(adapters.ExtractorRegistry), dbCount, apiCount)
}
