package output

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/adapters"
	"github.com/rayyan-41/Tinkit/internal/schema"
)

// TestBuildFileEntries_MultiCategory verifies that a file named by three
// categories appears once, with all three populated. The index exists to
// remove the join a consuming agent would otherwise do across shards; if a
// file appears multiple times, the join is not done.
func TestBuildFileEntries_MultiCategory(t *testing.T) {
	results := map[string]*adapters.CategoryResult{
		"security": {
			Category: "security",
			Status:   schema.StatusSucceeded,
			Findings: []schema.Finding{
				{ID: "sec1", File: "auth/routes.py", RuleID: "sql-injection", LineStart: 10, Severity: "high"},
			},
		},
		"secrets": {
			Category: "secrets",
			Status:   schema.StatusSucceeded,
			Findings: []schema.Finding{
				{ID: "sec2", File: "auth/routes.py", RuleID: "AWS", LineStart: 30},
			},
		},
		"api": {
			Category: "api",
			Status:   schema.StatusSucceeded,
			Endpoints: []schema.Endpoint{
				{Method: "POST", Path: "/auth/login", Handler: "login", File: "auth/routes.py"},
			},
		},
	}

	entries := buildFileEntries("", results)

	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}
	if entries[0].Path != "auth/routes.py" {
		t.Errorf("path = %q, want auth/routes.py", entries[0].Path)
	}
	if len(entries[0].Security) != 1 {
		t.Errorf("security findings = %d, want 1", len(entries[0].Security))
	}
	if len(entries[0].Secrets) != 1 {
		t.Errorf("secrets findings = %d, want 1", len(entries[0].Secrets))
	}
	if len(entries[0].Endpoints) != 1 {
		t.Errorf("endpoints = %d, want 1", len(entries[0].Endpoints))
	}
}

// TestBuildFileEntries_NoOrphans verifies that a file named by nothing does
// not appear at all. The index is not a directory listing.
func TestBuildFileEntries_NoOrphans(t *testing.T) {
	results := map[string]*adapters.CategoryResult{
		"security": {
			Category: "security",
			Status:   schema.StatusSucceeded,
			Findings: []schema.Finding{
				{ID: "sec1", File: "auth/routes.py", RuleID: "xss", LineStart: 5, Severity: "medium"},
			},
		},
	}

	entries := buildFileEntries("", results)

	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}
	if entries[0].Path != "auth/routes.py" {
		t.Errorf("unexpected path %q", entries[0].Path)
	}
}

// TestBuildFileEntries_SortStable verifies that sort order is stable
// regardless of the order results are supplied in. Map iteration in Go is
// nondeterministic; the index must sort explicitly (section 2.1).
func TestBuildFileEntries_SortStable(t *testing.T) {
	// Build two results maps with the same data in different map-insertion
	// orders. Go map iteration is randomised, so running buildFileEntries
	// multiple times exercises the sort.
	base := map[string]*adapters.CategoryResult{
		"security": {
			Category: "security",
			Status:   schema.StatusSucceeded,
			Findings: []schema.Finding{
				{ID: "a", File: "z_last.py", RuleID: "r1", LineStart: 1},
				{ID: "b", File: "a_first.py", RuleID: "r2", LineStart: 2},
				{ID: "c", File: "m_middle.py", RuleID: "r3", LineStart: 3},
			},
		},
	}

	for i := 0; i < 10; i++ {
		entries := buildFileEntries("", base)
		if len(entries) != 3 {
			t.Fatalf("iteration %d: expected 3 entries, got %d", i, len(entries))
		}
		if entries[0].Path != "a_first.py" {
			t.Errorf("iteration %d: first = %q, want a_first.py", i, entries[0].Path)
		}
		if entries[1].Path != "m_middle.py" {
			t.Errorf("iteration %d: second = %q, want m_middle.py", i, entries[1].Path)
		}
		if entries[2].Path != "z_last.py" {
			t.Errorf("iteration %d: third = %q, want z_last.py", i, entries[2].Path)
		}
	}
}

// TestBuildFileEntries_EmptyScan verifies that an empty scan produces a valid,
// empty index rather than null or a missing file.
func TestBuildFileEntries_EmptyScan(t *testing.T) {
	results := map[string]*adapters.CategoryResult{}
	entries := buildFileEntries("", results)

	if entries == nil {
		t.Fatal("entries is nil; want non-nil empty slice")
	}
	if len(entries) != 0 {
		t.Errorf("expected 0 entries, got %d", len(entries))
	}
}

// TestBuildModuleEntries verifies that module keys agree with the classifier's
// structural classification -- the top-level directory -- rather than with a
// second scheme.
func TestBuildModuleEntries(t *testing.T) {
	files := []schema.FileEntry{
		{Path: "auth/routes.py", Security: []schema.FindingRef{{ID: "s1"}}},
		{Path: "auth/models.py", Tables: []string{"users"}},
		{Path: "payments/routes.py", Endpoints: []schema.EndpointRef{{Method: "POST", Path: "/pay"}}},
		{Path: "main.py"},
	}

	modules := buildModuleEntries(files)

	// Expect three modules: ".", "auth", "payments", sorted.
	if len(modules) != 3 {
		t.Fatalf("expected 3 modules, got %d", len(modules))
	}

	// Sorted: ".", "auth", "payments".
	if modules[0].Module != "." {
		t.Errorf("module[0] = %q, want \".\"", modules[0].Module)
	}
	if modules[0].TotalFiles != 1 {
		t.Errorf("root total_files = %d, want 1", modules[0].TotalFiles)
	}

	if modules[1].Module != "auth" {
		t.Errorf("module[1] = %q, want auth", modules[1].Module)
	}
	if modules[1].Security != 1 {
		t.Errorf("auth security = %d, want 1", modules[1].Security)
	}
	if modules[1].Tables != 1 {
		t.Errorf("auth tables = %d, want 1", modules[1].Tables)
	}
	if modules[1].TotalFiles != 2 {
		t.Errorf("auth total_files = %d, want 2", modules[1].TotalFiles)
	}

	if modules[2].Module != "payments" {
		t.Errorf("module[2] = %q, want payments", modules[2].Module)
	}
	if modules[2].Endpoints != 1 {
		t.Errorf("payments endpoints = %d, want 1", modules[2].Endpoints)
	}
}

// TestBuildAndWriteIndex_Integration verifies that the full write path
// produces valid JSON files that round-trip correctly.
func TestBuildAndWriteIndex_Integration(t *testing.T) {
	dir := t.TempDir()
	latestDir := filepath.Join(dir, ".tinkit", "latest")

	results := map[string]*adapters.CategoryResult{
		"security": {
			Category: "security",
			Status:   schema.StatusSucceeded,
			Findings: []schema.Finding{
				{ID: "f1", File: "auth/routes.py", RuleID: "sqli", LineStart: 10, Severity: "high"},
			},
		},
		"api": {
			Category: "api",
			Status:   schema.StatusSucceeded,
			Endpoints: []schema.Endpoint{
				{Method: "POST", Path: "/auth/login", File: "auth/routes.py"},
			},
		},
	}

	if err := BuildAndWriteIndex(latestDir, "", results); err != nil {
		t.Fatalf("BuildAndWriteIndex: %v", err)
	}

	// Verify by_file.json round-trips.
	byFileData, err := os.ReadFile(filepath.Join(latestDir, "index", "by_file.json"))
	if err != nil {
		t.Fatalf("read by_file.json: %v", err)
	}
	var fileIndex schema.FileIndex
	if err := json.Unmarshal(byFileData, &fileIndex); err != nil {
		t.Fatalf("unmarshal by_file.json: %v", err)
	}
	if fileIndex.TinkitSchemaVersion != schema.TinkitSchemaVersion {
		t.Errorf("schema version = %q, want %q", fileIndex.TinkitSchemaVersion, schema.TinkitSchemaVersion)
	}
	if len(fileIndex.Files) != 1 {
		t.Fatalf("files = %d, want 1", len(fileIndex.Files))
	}
	if fileIndex.Files[0].Path != "auth/routes.py" {
		t.Errorf("path = %q, want auth/routes.py", fileIndex.Files[0].Path)
	}

	// Verify by_module.json round-trips.
	byModData, err := os.ReadFile(filepath.Join(latestDir, "index", "by_module.json"))
	if err != nil {
		t.Fatalf("read by_module.json: %v", err)
	}
	var moduleIndex schema.ModuleIndex
	if err := json.Unmarshal(byModData, &moduleIndex); err != nil {
		t.Fatalf("unmarshal by_module.json: %v", err)
	}
	if len(moduleIndex.Modules) != 1 {
		t.Fatalf("modules = %d, want 1", len(moduleIndex.Modules))
	}
	if moduleIndex.Modules[0].Module != "auth" {
		t.Errorf("module = %q, want auth", moduleIndex.Modules[0].Module)
	}
}

// TestBuildFileEntries_FindingRefSort verifies that per-category finding lists
// sort by line_start then id, so two findings on one line have a stable order.
func TestBuildFileEntries_FindingRefSort(t *testing.T) {
	results := map[string]*adapters.CategoryResult{
		"security": {
			Category: "security",
			Status:   schema.StatusSucceeded,
			Findings: []schema.Finding{
				{ID: "zzz", File: "app.py", RuleID: "r1", LineStart: 10},
				{ID: "aaa", File: "app.py", RuleID: "r2", LineStart: 10},
				{ID: "mid", File: "app.py", RuleID: "r3", LineStart: 5},
			},
		},
	}

	entries := buildFileEntries("", results)
	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}

	refs := entries[0].Security
	if len(refs) != 3 {
		t.Fatalf("expected 3 refs, got %d", len(refs))
	}
	// line 5 first, then line 10 sorted by id: aaa < zzz
	if refs[0].ID != "mid" || refs[0].LineStart != 5 {
		t.Errorf("ref[0] = %+v, want line 5 / id mid", refs[0])
	}
	if refs[1].ID != "aaa" || refs[1].LineStart != 10 {
		t.Errorf("ref[1] = %+v, want line 10 / id aaa", refs[1])
	}
	if refs[2].ID != "zzz" || refs[2].LineStart != 10 {
		t.Errorf("ref[2] = %+v, want line 10 / id zzz", refs[2])
	}
}

// TestBuildFileEntries_Database verifies that database schemas map their
// source file to the table names it declares.
func TestBuildFileEntries_Database(t *testing.T) {
	results := map[string]*adapters.CategoryResult{
		"database": {
			Category: "database",
			Status:   schema.StatusSucceeded,
			Schemas: []schema.TableSchema{
				{
					Source: "auth/models.py",
					Tables: []schema.Table{
						{Name: "users"},
						{Name: "sessions"},
					},
				},
			},
		},
	}

	entries := buildFileEntries("", results)
	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}
	if len(entries[0].Tables) != 2 {
		t.Fatalf("tables = %d, want 2", len(entries[0].Tables))
	}
	// Tables are sorted.
	if entries[0].Tables[0] != "sessions" {
		t.Errorf("tables[0] = %q, want sessions", entries[0].Tables[0])
	}
	if entries[0].Tables[1] != "users" {
		t.Errorf("tables[1] = %q, want users", entries[0].Tables[1])
	}
}

// A great many repositories put everything under src/ or app/. Keying the
// module on the first path component alone collapsed all of them to one
// module, which makes by_module.json a single row saying nothing -- on exactly
// the large repositories this index exists for.
func TestModuleKeyDescendsThroughSourceContainers(t *testing.T) {
	cases := []struct {
		path string
		want string
	}{
		{"auth/routes.py", "auth"},
		{"src/auth/routes.ts", "src/auth"},
		{"src/payments/api/handler.ts", "src/payments"},
		{"app/models/user.rb", "app/models"},
		{"internal/adapters/checkov.go", "internal/adapters"},
		{"packages/ui/button.tsx", "packages/ui"},
		{"main.go", "."},
		{"src/main.ts", "src"},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			if got := moduleKey(tc.path); got != tc.want {
				t.Errorf("moduleKey(%q) = %q, want %q", tc.path, got, tc.want)
			}
		})
	}
}
