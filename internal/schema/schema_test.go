package schema

import (
	"encoding/json"
	"testing"
)

func TestTinkitCheck_RoundTrip(t *testing.T) {
	original := &TinkitCheck{
		TinkitSchemaVersion: TinkitSchemaVersion,
		CheckID:             "test-uuid",
		GeneratedAt:         "2026-08-17T14:29:40Z",
		DurationMs:          4210,
		Repo: RepoInfo{
			Path:      "/repo",
			CommitSHA: "abc123",
			Branch:    "main",
			IsDirty:   false,
		},
		Stats: RepoStats{
			TotalFiles: 100,
			TotalLOC:   5000,
			Languages: []Language{
				{Name: "Python", LOC: 3000, FileCount: 50, Percent: 60.0},
			},
		},
		CodeOrganization: CodeOrganization{
			Style:      StyleDomainOrganized,
			Confidence: ConfidenceHigh,
			Signals:    []string{"top-level dirs look like domains"},
			RecommendedGroupingStrategy: map[string]GroupingStrategy{
				"api": GroupByDirectoryPrefix,
			},
		},
		Applicability: map[string]ApplicabilityEntry{
			"security": {Status: StatusSucceeded, Tools: []string{"semgrep"}, Reason: "python detected"},
		},
	}

	data, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	decoded := &TinkitCheck{}
	if err := json.Unmarshal(data, decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if decoded.TinkitSchemaVersion != original.TinkitSchemaVersion {
		t.Errorf("schema version mismatch")
	}
	if decoded.Repo.CommitSHA != original.Repo.CommitSHA {
		t.Errorf("commit SHA mismatch")
	}
	if decoded.CodeOrganization.Style != original.CodeOrganization.Style {
		t.Errorf("code org style mismatch")
	}
	if decoded.Applicability["security"].Status != StatusSucceeded {
		t.Errorf("applicability status mismatch")
	}
}

func TestTinkitManifest_RoundTrip(t *testing.T) {
	original := &TinkitManifest{
		TinkitSchemaVersion: TinkitSchemaVersion,
		Run: RunInfo{
			RunNumber:    7,
			Timestamp:    "2026-08-17T14:35:02Z",
			DurationSecs: 312,
			CommitSHA:    "abc123",
			Branch:       "main",
			Mode:         "complete",
		},
		ToolVersions: map[string]ToolVersion{
			"semgrep": {BinaryVersion: "1.0.0"},
		},
		Categories: map[string]CategoryInfo{
			"security": {Status: StatusSucceeded, TotalFindings: 14, Path: ".tinkit/latest/security.json"},
			"api": {
				Status:         StatusSucceeded,
				TotalEndpoints: 340,
				GroupedBy:      "filename_stem_cluster",
				Shards:         []string{"auth", "payments", "other"},
				Index:          ".tinkit/latest/api/_index.json",
			},
		},
	}

	data, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	decoded := &TinkitManifest{}
	if err := json.Unmarshal(data, decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if decoded.Run.RunNumber != 7 {
		t.Errorf("run number mismatch")
	}
	if decoded.Categories["api"].GroupedBy != "filename_stem_cluster" {
		t.Errorf("api grouping mismatch")
	}
}

func TestCategoryShard_RoundTrip(t *testing.T) {
	original := &CategoryShard{
		TinkitSchemaVersion: TinkitSchemaVersion,
		Category:            "security",
		Status:              StatusSucceeded,
		Findings: []Finding{
			{
				ID:         "sha256:abc",
				SourceTool: "semgrep",
				RuleID:     "python.flask.security.sqli",
				Severity:   "high",
				CWE:        []string{"CWE-89"},
				File:       "src/api/users.py",
				LineStart:  42,
				LineEnd:    44,
				Message:    "SQL injection",
			},
		},
	}

	data, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	decoded := &CategoryShard{}
	if err := json.Unmarshal(data, decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if decoded.Findings[0].Severity != "high" {
		t.Errorf("severity mismatch")
	}
}

func TestTinkitDiff_RoundTrip(t *testing.T) {
	original := &TinkitDiff{
		TinkitSchemaVersion: TinkitSchemaVersion,
		Compared:            DiffCompared{From: "T4_abc", To: "T7_def"},
		Summary:             DiffSummary{New: 2, Resolved: 5, Modified: 1, Unchanged: 41},
		Categories: map[string]DiffCategory{
			"security": {
				New:      []Finding{{ID: "new1", RuleID: "rule1"}},
				Resolved: []Finding{{ID: "old1", RuleID: "rule2"}},
			},
		},
	}

	data, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	decoded := &TinkitDiff{}
	if err := json.Unmarshal(data, decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if decoded.Summary.New != 2 {
		t.Errorf("summary new mismatch")
	}
	if len(decoded.Categories["security"].New) != 1 {
		t.Errorf("security new findings mismatch")
	}
}
