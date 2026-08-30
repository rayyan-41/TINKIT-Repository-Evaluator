package output

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/adapters"
	"github.com/rayyan-41/Tinkit/internal/schema"
)

// TestBuildAndWriteSymbolIndex_Integration verifies that the full write path
// produces a valid JSON file that round-trips correctly.
func TestBuildAndWriteSymbolIndex_Integration(t *testing.T) {
	dir := t.TempDir()
	indexDir := filepath.Join(dir, ".tinkit", "latest", "index")
	if err := os.MkdirAll(indexDir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	results := map[string]*adapters.CategoryResult{
		"symbols": {
			Category: "symbols",
			Status:   schema.StatusSucceeded,
			Symbols: []schema.SymbolEntry{
				{
					Name: "login",
					Defs: []schema.SymbolLocation{
						{File: "auth/routes.py", Line: 9, Kind: "function"},
					},
				},
				{
					Name: "User",
					Defs: []schema.SymbolLocation{
						{File: "auth/models.py", Line: 6, Kind: "class"},
					},
				},
			},
		},
	}

	if err := BuildAndWriteSymbolIndex(indexDir, results); err != nil {
		t.Fatalf("BuildAndWriteSymbolIndex: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(indexDir, "by_symbol.json"))
	if err != nil {
		t.Fatalf("read by_symbol.json: %v", err)
	}

	var idx schema.SymbolIndex
	if err := json.Unmarshal(data, &idx); err != nil {
		t.Fatalf("unmarshal by_symbol.json: %v", err)
	}
	if idx.TinkitSchemaVersion != schema.TinkitSchemaVersion {
		t.Errorf("schema version = %q, want %q", idx.TinkitSchemaVersion, schema.TinkitSchemaVersion)
	}
	if len(idx.Symbols) != 2 {
		t.Fatalf("symbols = %d, want 2", len(idx.Symbols))
	}
}

// TestBuildAndWriteSymbolIndex_Empty verifies that a missing symbols result
// produces a valid empty index, not a missing file.
func TestBuildAndWriteSymbolIndex_Empty(t *testing.T) {
	dir := t.TempDir()
	indexDir := filepath.Join(dir, ".tinkit", "latest", "index")
	if err := os.MkdirAll(indexDir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	results := map[string]*adapters.CategoryResult{}

	if err := BuildAndWriteSymbolIndex(indexDir, results); err != nil {
		t.Fatalf("BuildAndWriteSymbolIndex: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(indexDir, "by_symbol.json"))
	if err != nil {
		t.Fatalf("read by_symbol.json: %v", err)
	}

	var idx schema.SymbolIndex
	if err := json.Unmarshal(data, &idx); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if idx.Symbols == nil {
		t.Error("symbols is nil; want non-nil empty slice")
	}
	if len(idx.Symbols) != 0 {
		t.Errorf("symbols = %d, want 0", len(idx.Symbols))
	}
}

// TestComputeHotspots_Join verifies that hotspots correctly join churn data
// with finding density.
func TestComputeHotspots_Join(t *testing.T) {
	results := map[string]*adapters.CategoryResult{
		"git_history": {
			Category: "git_history",
			Status:   schema.StatusSucceeded,
			FileChurn: []schema.FileChurnEntry{
				{Path: "auth/routes.py", Commits: 10},
				{Path: "main.py", Commits: 5},
				{Path: "payments/routes.py", Commits: 3},
			},
		},
		"security": {
			Category: "security",
			Status:   schema.StatusSucceeded,
			Findings: []schema.Finding{
				{ID: "f1", File: "auth/routes.py", RuleID: "sqli", LineStart: 10},
				{ID: "f2", File: "auth/routes.py", RuleID: "xss", LineStart: 20},
			},
		},
		"secrets": {
			Category: "secrets",
			Status:   schema.StatusSucceeded,
			Findings: []schema.Finding{
				{ID: "s1", File: "auth/routes.py", RuleID: "AWS", LineStart: 30},
			},
		},
	}

	hotspots := computeHotspots("", results)

	if len(hotspots) != 3 {
		t.Fatalf("expected 3 hotspots, got %d", len(hotspots))
	}

	// auth/routes.py: 10 churn, 3 findings -- ranked first.
	if hotspots[0].Path != "auth/routes.py" {
		t.Errorf("hotspot[0] = %q, want auth/routes.py", hotspots[0].Path)
	}
	if hotspots[0].Churn != 10 {
		t.Errorf("hotspot[0].churn = %d, want 10", hotspots[0].Churn)
	}
	if hotspots[0].Findings != 3 {
		t.Errorf("hotspot[0].findings = %d, want 3", hotspots[0].Findings)
	}

	// main.py: 5 churn, 0 findings -- ranked second by churn.
	if hotspots[1].Path != "main.py" {
		t.Errorf("hotspot[1] = %q, want main.py", hotspots[1].Path)
	}
	if hotspots[1].Findings != 0 {
		t.Errorf("hotspot[1].findings = %d, want 0", hotspots[1].Findings)
	}
}

// TestComputeHotspots_NoChurn verifies that a repo with no churn data
// produces nil hotspots.
func TestComputeHotspots_NoChurn(t *testing.T) {
	results := map[string]*adapters.CategoryResult{
		"security": {
			Category: "security",
			Status:   schema.StatusSucceeded,
			Findings: []schema.Finding{
				{ID: "f1", File: "app.py", RuleID: "xss", LineStart: 5},
			},
		},
	}

	hotspots := computeHotspots("", results)
	if hotspots != nil {
		t.Errorf("expected nil hotspots without churn data, got %v", hotspots)
	}
}

// TestComputeHotspots_TiesBreakOnPath verifies that two files with equal
// churn and equal findings sort by path ascending (section 2.1).
func TestComputeHotspots_TiesBreakOnPath(t *testing.T) {
	results := map[string]*adapters.CategoryResult{
		"git_history": {
			Category: "git_history",
			Status:   schema.StatusSucceeded,
			FileChurn: []schema.FileChurnEntry{
				{Path: "z_last.py", Commits: 5},
				{Path: "a_first.py", Commits: 5},
				{Path: "m_middle.py", Commits: 5},
			},
		},
	}

	hotspots := computeHotspots("", results)
	if len(hotspots) != 3 {
		t.Fatalf("expected 3 hotspots, got %d", len(hotspots))
	}

	if hotspots[0].Path != "a_first.py" {
		t.Errorf("hotspot[0] = %q, want a_first.py", hotspots[0].Path)
	}
	if hotspots[1].Path != "m_middle.py" {
		t.Errorf("hotspot[1] = %q, want m_middle.py", hotspots[1].Path)
	}
	if hotspots[2].Path != "z_last.py" {
		t.Errorf("hotspot[2] = %q, want z_last.py", hotspots[2].Path)
	}
}

// TestComputeHotspots_TiesBreakOnFindings verifies that two files with equal
// churn sort by findings descending.
func TestComputeHotspots_TiesBreakOnFindings(t *testing.T) {
	results := map[string]*adapters.CategoryResult{
		"git_history": {
			Category: "git_history",
			Status:   schema.StatusSucceeded,
			FileChurn: []schema.FileChurnEntry{
				{Path: "clean.py", Commits: 5},
				{Path: "dirty.py", Commits: 5},
			},
		},
		"security": {
			Category: "security",
			Status:   schema.StatusSucceeded,
			Findings: []schema.Finding{
				{ID: "f1", File: "dirty.py", RuleID: "xss", LineStart: 1},
			},
		},
	}

	hotspots := computeHotspots("", results)
	if len(hotspots) != 2 {
		t.Fatalf("expected 2 hotspots, got %d", len(hotspots))
	}

	// dirty.py has 1 finding, clean.py has 0 -- dirty ranks first.
	if hotspots[0].Path != "dirty.py" {
		t.Errorf("hotspot[0] = %q, want dirty.py", hotspots[0].Path)
	}
	if hotspots[1].Path != "clean.py" {
		t.Errorf("hotspot[1] = %q, want clean.py", hotspots[1].Path)
	}
}

// TestBuildAndWriteHotspots_Integration verifies the full write path
// produces valid JSON.
func TestBuildAndWriteHotspots_Integration(t *testing.T) {
	dir := t.TempDir()
	indexDir := filepath.Join(dir, ".tinkit", "latest", "index")
	if err := os.MkdirAll(indexDir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	results := map[string]*adapters.CategoryResult{
		"git_history": {
			Category: "git_history",
			Status:   schema.StatusSucceeded,
			FileChurn: []schema.FileChurnEntry{
				{Path: "app.py", Commits: 10},
			},
		},
	}

	if err := BuildAndWriteHotspots(indexDir, "", results); err != nil {
		t.Fatalf("BuildAndWriteHotspots: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(indexDir, "hotspots.json"))
	if err != nil {
		t.Fatalf("read hotspots.json: %v", err)
	}

	var idx schema.HotspotIndex
	if err := json.Unmarshal(data, &idx); err != nil {
		t.Fatalf("unmarshal hotspots.json: %v", err)
	}
	if idx.TinkitSchemaVersion != schema.TinkitSchemaVersion {
		t.Errorf("schema version = %q, want %q", idx.TinkitSchemaVersion, schema.TinkitSchemaVersion)
	}
	if len(idx.Hotspots) != 1 {
		t.Fatalf("hotspots = %d, want 1", len(idx.Hotspots))
	}
	if idx.Hotspots[0].Path != "app.py" {
		t.Errorf("path = %q, want app.py", idx.Hotspots[0].Path)
	}
}
