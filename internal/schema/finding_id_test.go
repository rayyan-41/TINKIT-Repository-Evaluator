package schema

import "testing"

func TestComputeFindingID_Deterministic(t *testing.T) {
	id1 := ComputeFindingID("security", "semgrep", "rule.sqli", "src/api/users.py", "hash123")
	id2 := ComputeFindingID("security", "semgrep", "rule.sqli", "src/api/users.py", "hash123")
	if id1 != id2 {
		t.Errorf("expected same ID, got %s and %s", id1, id2)
	}
}

func TestComputeFindingID_DifferentInputs(t *testing.T) {
	id1 := ComputeFindingID("security", "semgrep", "rule.sqli", "src/api/users.py", "hash123")
	id2 := ComputeFindingID("security", "semgrep", "rule.xss", "src/api/users.py", "hash123")
	if id1 == id2 {
		t.Error("expected different IDs for different rule IDs")
	}
}

func TestComputeFindingID_StableAcrossLineNumbers(t *testing.T) {
	id1 := ComputeFindingID("security", "semgrep", "rule.sqli", "src/api/users.py", "same_snippet")
	id2 := ComputeFindingID("security", "semgrep", "rule.sqli", "src/api/users.py", "same_snippet")
	if id1 != id2 {
		t.Error("finding ID should be stable when snippet is the same, regardless of line number")
	}
}

func TestComputeFindingID_SHA256Format(t *testing.T) {
	id := ComputeFindingID("security", "semgrep", "rule.sqli", "src/api/users.py", "hash123")
	if len(id) != 71 || id[:7] != "sha256:" {
		t.Errorf("expected sha256: prefix with 64 hex chars, got %q", id)
	}
}
