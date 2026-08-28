package output

import (
	"strings"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

func TestRenderManifestMarkdown_Deterministic(t *testing.T) {
	m := &schema.TinkitManifest{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		Run:                 schema.RunInfo{RunNumber: 1, CommitSHA: "abc123", Branch: "main", Mode: "complete", DurationSecs: 60},
		Categories: map[string]schema.CategoryInfo{
			"security": {Status: schema.StatusSucceeded, TotalFindings: 5, Path: ".tinkit/latest/security.json"},
		},
	}

	out1 := RenderManifestMarkdown(m)
	out2 := RenderManifestMarkdown(m)
	if out1 != out2 {
		t.Error("markdown rendering not deterministic")
	}
}

func TestRenderManifestMarkdown_ContainsCategories(t *testing.T) {
	m := &schema.TinkitManifest{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		Run:                 schema.RunInfo{RunNumber: 1, CommitSHA: "abc", Branch: "main", Mode: "complete"},
		Categories: map[string]schema.CategoryInfo{
			"security": {Status: schema.StatusSucceeded, TotalFindings: 3, Path: "security.json"},
			"api":      {Status: schema.StatusSucceeded, TotalEndpoints: 10, GroupedBy: "route_prefix", Path: "api/_index.json"},
		},
	}

	out := RenderManifestMarkdown(m)
	if !strings.Contains(out, "security") {
		t.Error("missing security category")
	}
	if !strings.Contains(out, "10 endpoints") {
		t.Error("missing api endpoint count")
	}
}

func TestRenderCategoryMarkdown_Empty(t *testing.T) {
	shard := &schema.CategoryShard{
		Category: "secrets",
		Status:   schema.StatusSucceededEmpty,
	}
	out := RenderCategoryMarkdown(shard)
	if !strings.Contains(out, "No findings") {
		t.Error("should indicate no findings")
	}
}

func TestRenderCategoryMarkdown_WithFindings(t *testing.T) {
	shard := &schema.CategoryShard{
		Category: "security",
		Status:   schema.StatusSucceeded,
		Findings: []schema.Finding{
			{ID: "abc123", Severity: "high", File: "src/app.py", LineStart: 10, LineEnd: 12, RuleID: "sqli", Message: "SQL injection"},
		},
	}
	out := RenderCategoryMarkdown(shard)
	if !strings.Contains(out, "high") {
		t.Error("missing severity")
	}
	if !strings.Contains(out, "SQL injection") {
		t.Error("missing message")
	}
}

func TestRenderAPIIndexMarkdown(t *testing.T) {
	index := &schema.APIIndex{
		Category:           "api",
		GroupedBy:          "route_prefix",
		GroupingConfidence: "high",
		TotalEndpoints:     20,
		Shards: []schema.APIShardRef{
			{Name: "auth", Count: 5, Path: "shards/auth.json"},
		},
	}
	out := RenderAPIIndexMarkdown(index)
	if !strings.Contains(out, "route_prefix") {
		t.Error("missing grouping strategy")
	}
	if !strings.Contains(out, "auth") {
		t.Error("missing shard name")
	}
}

func TestRenderDiffMarkdown(t *testing.T) {
	d := &schema.TinkitDiff{
		Compared: schema.DiffCompared{From: "T1", To: "T2"},
		Summary:  schema.DiffSummary{New: 1, Resolved: 0, Modified: 0, Unchanged: 5},
		Categories: map[string]schema.DiffCategory{
			"security": {
				New: []schema.Finding{{RuleID: "sqli", Severity: "high", File: "app.py", Message: "new finding"}},
			},
		},
	}
	out := RenderDiffMarkdown(d)
	if !strings.Contains(out, "1 new") {
		t.Error("missing new count")
	}
	if !strings.Contains(out, "sqli") {
		t.Error("missing rule ID")
	}
}

func TestRenderManifestMarkdown_NotApplicableNote(t *testing.T) {
	t.Run("present when a category is not_applicable", func(t *testing.T) {
		m := &schema.TinkitManifest{
			TinkitSchemaVersion: schema.TinkitSchemaVersion,
			Run:                 schema.RunInfo{RunNumber: 1, CommitSHA: "abc", Branch: "main", Mode: "complete"},
			Categories: map[string]schema.CategoryInfo{
				"security": {Status: schema.StatusSucceeded, TotalFindings: 3, Path: "security.json"},
				"secrets":  {Status: schema.StatusNotApplicable, Reason: "tool is not installed"},
			},
		}
		out := RenderManifestMarkdown(m)
		if !strings.Contains(out, "not_applicable` means a stage was never attempted") {
			t.Error("missing not_applicable note")
		}
		if !strings.Contains(out, "Verify any `not_applicable` category against source") {
			t.Error("missing verification instruction")
		}
	})

	t.Run("absent when none are not_applicable", func(t *testing.T) {
		m := &schema.TinkitManifest{
			TinkitSchemaVersion: schema.TinkitSchemaVersion,
			Run:                 schema.RunInfo{RunNumber: 1, CommitSHA: "abc", Branch: "main", Mode: "complete"},
			Categories: map[string]schema.CategoryInfo{
				"security": {Status: schema.StatusSucceeded, TotalFindings: 3, Path: "security.json"},
				"secrets":  {Status: schema.StatusSucceededEmpty, Path: "secrets.json"},
			},
		}
		out := RenderManifestMarkdown(m)
		if strings.Contains(out, "not_applicable` means") {
			t.Error("note should not appear when no category is not_applicable")
		}
	})

	t.Run("table rows unchanged by the note", func(t *testing.T) {
		m := &schema.TinkitManifest{
			TinkitSchemaVersion: schema.TinkitSchemaVersion,
			Run:                 schema.RunInfo{RunNumber: 1, CommitSHA: "abc", Branch: "main", Mode: "complete"},
			Categories: map[string]schema.CategoryInfo{
				"security": {Status: schema.StatusSucceeded, TotalFindings: 3, Path: "security.json"},
				"secrets":  {Status: schema.StatusNotApplicable, Reason: "tool is not installed"},
			},
		}
		out := RenderManifestMarkdown(m)
		if !strings.Contains(out, "| security | succeeded |") {
			t.Error("security row missing or altered")
		}
		if !strings.Contains(out, "| secrets | not_applicable |") {
			t.Error("secrets row missing or altered")
		}
	})
}

// The manifest link used to be labelled "<name>.md" while pointing at the
// JSON path, and api -- which carries an index rather than a single path --
// rendered an empty href.
func TestCategoryLink(t *testing.T) {
	label, href := categoryLink("security", schema.CategoryInfo{Path: ".tinkit/latest/security.json"})
	if href != ".tinkit/latest/security.md" {
		t.Errorf("security href: %q", href)
	}
	if label != "security.md" {
		t.Errorf("security label: %q", label)
	}

	label, href = categoryLink("api", schema.CategoryInfo{Index: ".tinkit/latest/api/_index.json"})
	if href != ".tinkit/latest/api/_index.md" {
		t.Errorf("api href: %q", href)
	}
	if label != "_index.md" {
		t.Errorf("api label: %q", label)
	}

	label, href = categoryLink("call_graph", schema.CategoryInfo{})
	if href != "" || label != "call_graph" {
		t.Errorf("empty category: label=%q href=%q", label, href)
	}
}
