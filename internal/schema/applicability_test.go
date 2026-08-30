package schema

import (
	"encoding/json"
	"testing"
)

func TestApplicabilityShouldRun(t *testing.T) {
	// Uncertain runs the stage. A false negative loses a whole category
	// silently; a false positive costs one stage reporting succeeded_empty.
	cases := map[Applicability]bool{
		ApplicableYes:       true,
		ApplicableUncertain: true,
		ApplicableNo:        false,
	}
	for verdict, want := range cases {
		if got := verdict.ShouldRun(); got != want {
			t.Errorf("%q.ShouldRun() = %v, want %v", verdict, got, want)
		}
	}
}

func TestApplicabilityIsNotRunStatus(t *testing.T) {
	// The applicability table used to reuse Status and emit "succeeded" for a
	// stage that had not been attempted. Section 7.7's vocabulary is its own.
	entry := ApplicabilityEntry{Status: ApplicableYes, Tools: []string{"semgrep"}, Reason: "python detected"}
	data, err := json.Marshal(entry)
	if err != nil {
		t.Fatalf("marshalling: %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshalling: %v", err)
	}
	if decoded["status"] != "applicable" {
		t.Errorf("expected status \"applicable\", got %v", decoded["status"])
	}
	if string(StatusSucceeded) == string(ApplicableYes) {
		t.Error("applicability and run status must not share a value")
	}
}

func TestAllCategoriesCoversTheManifest(t *testing.T) {
	// Every category appears in every manifest, so a reader can tell an
	// inapplicable category from one Tinkit does not support.
	want := map[string]bool{
		"api": true, "call_graph": true, "database": true, "dependencies": true,
		"git_history": true, "platforms": true, "secrets": true, "security": true,
		"symbols": true,
	}
	if len(AllCategories) != len(want) {
		t.Fatalf("expected %d categories, got %d: %v", len(want), len(AllCategories), AllCategories)
	}
	for _, c := range AllCategories {
		if !want[c] {
			t.Errorf("unexpected category %q", c)
		}
	}
	for i := 1; i < len(AllCategories); i++ {
		if AllCategories[i-1] >= AllCategories[i] {
			t.Errorf("AllCategories must stay sorted for deterministic output: %v", AllCategories)
			break
		}
	}
}
