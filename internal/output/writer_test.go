package output

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

func TestWriteCheckOutput(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tinkit.check.json")

	check := &schema.TinkitCheck{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		CheckID:             "test",
		Repo:                schema.RepoInfo{Path: "/repo", CommitSHA: "abc", Branch: "main"},
		Stats:               schema.RepoStats{TotalFiles: 10, TotalLOC: 500},
		CodeOrganization:    schema.CodeOrganization{Style: schema.StyleDomainOrganized, Confidence: schema.ConfidenceHigh},
		Applicability:       map[string]schema.ApplicabilityEntry{},
		Estimate:            schema.Estimate{RecommendedMode: "complete"},
	}

	if err := WriteCheckOutput(path, check); err != nil {
		t.Fatalf("write: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}

	decoded := &schema.TinkitCheck{}
	if err := json.Unmarshal(data, decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if decoded.CheckID != "test" {
		t.Errorf("check ID mismatch")
	}
}

func TestWriteCategoryShard(t *testing.T) {
	dir := t.TempDir()
	latestDir := filepath.Join(dir, ".tinkit", "latest")

	shard := &schema.CategoryShard{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		Category:            "security",
		Status:              schema.StatusSucceeded,
		Findings:            []schema.Finding{{ID: "f1", Severity: "high"}},
	}

	if err := WriteCategoryShard(latestDir, "security", shard); err != nil {
		t.Fatalf("write: %v", err)
	}

	path := filepath.Join(latestDir, "security.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}

	decoded := &schema.CategoryShard{}
	if err := json.Unmarshal(data, decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if len(decoded.Findings) != 1 {
		t.Errorf("expected 1 finding, got %d", len(decoded.Findings))
	}
}

func TestWriteAPIShards(t *testing.T) {
	dir := t.TempDir()
	latestDir := filepath.Join(dir, ".tinkit", "latest")

	index := &schema.APIIndex{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		Category:            "api",
		GroupedBy:           "route_prefix",
		TotalEndpoints:      5,
		Shards: []schema.APIShardRef{
			{Name: "auth", Count: 3, Path: "shards/auth.json"},
			{Name: "users", Count: 2, Path: "shards/users.json"},
		},
	}

	shards := map[string]*schema.APIShard{
		"auth": {
			TinkitSchemaVersion: schema.TinkitSchemaVersion,
			Shard:               "auth",
			Endpoints:           []schema.Endpoint{{Method: "POST", Path: "/auth/login"}},
		},
		"users": {
			TinkitSchemaVersion: schema.TinkitSchemaVersion,
			Shard:               "users",
			Endpoints:           []schema.Endpoint{{Method: "GET", Path: "/users"}},
		},
	}

	if err := WriteAPIShards(latestDir, index, shards); err != nil {
		t.Fatalf("write: %v", err)
	}

	indexData, err := os.ReadFile(filepath.Join(latestDir, "api", "_index.json"))
	if err != nil {
		t.Fatalf("read index: %v", err)
	}

	decodedIndex := &schema.APIIndex{}
	if err := json.Unmarshal(indexData, decodedIndex); err != nil {
		t.Fatalf("unmarshal index: %v", err)
	}
	if len(decodedIndex.Shards) != 2 {
		t.Errorf("expected 2 shards, got %d", len(decodedIndex.Shards))
	}

	shardData, err := os.ReadFile(filepath.Join(latestDir, "api", "shards", "auth.json"))
	if err != nil {
		t.Fatalf("read auth shard: %v", err)
	}

	decodedShard := &schema.APIShard{}
	if err := json.Unmarshal(shardData, decodedShard); err != nil {
		t.Fatalf("unmarshal auth shard: %v", err)
	}
	if decodedShard.Endpoints[0].Path != "/auth/login" {
		t.Errorf("endpoint path mismatch")
	}
}
