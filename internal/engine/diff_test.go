package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

func TestDiffFindings_NewResolved(t *testing.T) {
	from := []schema.Finding{
		{ID: "f1", File: "a.py", Severity: "high"},
		{ID: "f2", File: "b.py", Severity: "medium"},
	}
	to := []schema.Finding{
		{ID: "f2", File: "b.py", Severity: "medium"},
		{ID: "f3", File: "c.py", Severity: "low"},
	}

	dc := diffFindings(from, to)
	if len(dc.New) != 1 || dc.New[0].ID != "f3" {
		t.Errorf("expected 1 new (f3), got %v", dc.New)
	}
	if len(dc.Resolved) != 1 || dc.Resolved[0].ID != "f1" {
		t.Errorf("expected 1 resolved (f1), got %v", dc.Resolved)
	}
	if len(dc.Modified) != 0 {
		t.Errorf("expected 0 modified, got %d", len(dc.Modified))
	}
}

func TestDiffFindings_Modified(t *testing.T) {
	from := []schema.Finding{
		{ID: "f1", File: "a.py", Severity: "high", LineStart: 10},
	}
	to := []schema.Finding{
		{ID: "f1", File: "a.py", Severity: "critical", LineStart: 10},
	}

	dc := diffFindings(from, to)
	if len(dc.Modified) != 1 {
		t.Fatalf("expected 1 modified, got %d", len(dc.Modified))
	}
	if dc.Modified[0].Before.Severity != "high" {
		t.Errorf("expected before severity high, got %q", dc.Modified[0].Before.Severity)
	}
	if dc.Modified[0].After.Severity != "critical" {
		t.Errorf("expected after severity critical, got %q", dc.Modified[0].After.Severity)
	}
}

func TestDiffFindings_Unchanged(t *testing.T) {
	from := []schema.Finding{
		{ID: "f1", File: "a.py", Severity: "high"},
	}
	to := []schema.Finding{
		{ID: "f1", File: "a.py", Severity: "high"},
	}

	dc := diffFindings(from, to)
	if len(dc.New) != 0 || len(dc.Resolved) != 0 || len(dc.Modified) != 0 {
		t.Errorf("expected no changes, got new=%d resolved=%d modified=%d",
			len(dc.New), len(dc.Resolved), len(dc.Modified))
	}
}

func TestRunDiff_WithShards(t *testing.T) {
	fromDir := t.TempDir()
	toDir := t.TempDir()

	fromShard := schema.CategoryShard{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		Category:            "security",
		Status:              schema.StatusSucceeded,
		Findings: []schema.Finding{
			{ID: "old1", SourceTool: "semgrep", RuleID: "rule1", File: "a.py", Severity: "high"},
			{ID: "keep", SourceTool: "semgrep", RuleID: "rule2", File: "b.py", Severity: "medium"},
		},
	}
	fromData, _ := json.Marshal(fromShard)
	os.WriteFile(filepath.Join(fromDir, "security.json"), fromData, 0644)

	toShard := schema.CategoryShard{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		Category:            "security",
		Status:              schema.StatusSucceeded,
		Findings: []schema.Finding{
			{ID: "keep", SourceTool: "semgrep", RuleID: "rule2", File: "b.py", Severity: "medium"},
			{ID: "new1", SourceTool: "semgrep", RuleID: "rule3", File: "c.py", Severity: "low"},
		},
	}
	toData, _ := json.Marshal(toShard)
	os.WriteFile(filepath.Join(toDir, "security.json"), toData, 0644)

	fromManifest := &schema.TinkitManifest{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		Run:                 schema.RunInfo{RunNumber: 1, CommitSHA: "aaa111"},
		Categories: map[string]schema.CategoryInfo{
			"security": {Status: schema.StatusSucceeded, TotalFindings: 2, Path: "security.json"},
		},
	}
	toManifest := &schema.TinkitManifest{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		Run:                 schema.RunInfo{RunNumber: 2, CommitSHA: "bbb222"},
		Categories: map[string]schema.CategoryInfo{
			"security": {Status: schema.StatusSucceeded, TotalFindings: 2, Path: "security.json"},
		},
	}

	diff, err := RunDiff(fromManifest, toManifest, fromDir, toDir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	secCat := diff.Categories["security"]
	if len(secCat.New) != 1 || secCat.New[0].ID != "new1" {
		t.Errorf("expected 1 new finding (new1), got %v", secCat.New)
	}
	if len(secCat.Resolved) != 1 || secCat.Resolved[0].ID != "old1" {
		t.Errorf("expected 1 resolved finding (old1), got %v", secCat.Resolved)
	}
}

func TestParseRunDirName(t *testing.T) {
	ts, n, sha, err := parseRunDirName("2026-08-17T14-30-00Z_T1_a1b2c3d")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if ts != "2026-08-17T14-30-00Z" {
		t.Errorf("timestamp mismatch: %s", ts)
	}
	if n != 1 {
		t.Errorf("run number mismatch: %d", n)
	}
	if sha != "a1b2c3d" {
		t.Errorf("sha mismatch: %s", sha)
	}
}

func TestShortSHA(t *testing.T) {
	if shortSHA("a1b2c3d4e5f6") != "a1b2c3d" {
		t.Errorf("expected 7 chars")
	}
	if shortSHA("abc") != "abc" {
		t.Error("short SHA should pass through")
	}
}

func TestResolveRef_RunNumber(t *testing.T) {
	dir := t.TempDir()
	runDir := filepath.Join(dir, "2026-08-17T14-30-00Z_T1_a1b2c3d")
	os.MkdirAll(runDir, 0755)

	manifest := &schema.TinkitManifest{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		Run:                 schema.RunInfo{RunNumber: 1, CommitSHA: "a1b2c3d"},
	}
	data, _ := json.Marshal(manifest)
	os.WriteFile(filepath.Join(runDir, "tinkit.json"), data, 0644)

	name, m, err := ResolveRef(dir, "T1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if name != "2026-08-17T14-30-00Z_T1_a1b2c3d" {
		t.Errorf("expected dir name, got %q", name)
	}
	if m.Run.CommitSHA != "a1b2c3d" {
		t.Errorf("expected commit sha a1b2c3d, got %q", m.Run.CommitSHA)
	}
}

func TestResolveRef_NotFound(t *testing.T) {
	dir := t.TempDir()
	_, _, err := ResolveRef(dir, "T99")
	if err == nil {
		t.Error("expected error for missing run")
	}
}

func TestEndpointsToFindings(t *testing.T) {
	endpoints := []schema.Endpoint{
		{Method: "GET", Path: "/users", File: "app.py", Handler: "app.py::get_users"},
	}
	findings := endpointsToFindings(endpoints)
	if len(findings) != 1 {
		t.Fatalf("expected 1 finding, got %d", len(findings))
	}
	if findings[0].RuleID != "GET /users" {
		t.Errorf("expected rule 'GET /users', got %q", findings[0].RuleID)
	}
}

// git_history and call_graph shards are not {findings: [...]} documents.
// Decoding them as one produced an empty list, so a run that added commits
// diffed as "nothing changed" -- a silent wrong answer rather than an error.
func TestLoadCategoryFindings_GitHistoryAndCallGraph(t *testing.T) {
	dir := t.TempDir()

	gh := schema.GitHistoryShard{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		Category:            "git_history",
		Status:              schema.StatusSucceeded,
		RecentCommits: []schema.Commit{
			{SHA: "aaa111", Message: "first"},
			{SHA: "bbb222", Message: "second"},
		},
	}
	data, _ := json.Marshal(gh)
	os.WriteFile(filepath.Join(dir, "git_history.json"), data, 0644)

	got := loadCategoryFindings("git_history", schema.CategoryInfo{Status: schema.StatusSucceeded}, dir)
	if len(got) != 2 {
		t.Fatalf("expected 2 commit findings, got %d", len(got))
	}
	if got[0].ID == got[1].ID {
		t.Error("commit findings must have distinct ids")
	}

	cg := schema.CallGraphShard{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		Category:            "call_graph",
		Status:              schema.StatusSucceeded,
		Edges: []schema.CallEdge{
			{From: "a", To: "b"},
			{From: "b", To: "c"},
		},
	}
	data, _ = json.Marshal(cg)
	os.WriteFile(filepath.Join(dir, "call_graph.json"), data, 0644)

	got = loadCategoryFindings("call_graph", schema.CategoryInfo{Status: schema.StatusSucceeded}, dir)
	if len(got) != 2 {
		t.Fatalf("expected 2 edge findings, got %d", len(got))
	}
	if got[0].ID == got[1].ID {
		t.Error("edge findings must have distinct ids")
	}
}
