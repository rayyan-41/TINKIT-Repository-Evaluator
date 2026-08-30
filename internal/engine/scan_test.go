package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/adapters"
	"github.com/rayyan-41/Tinkit/internal/config"
	"github.com/rayyan-41/Tinkit/internal/schema"
)

func TestRunScan_GitHistoryOnly(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not in PATH")
	}

	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "main.py"), []byte("print('hello')\n"), 0644)

	// Initialize a git repo so the git adapter can run
	exec.Command("git", "-C", dir, "init").Run()
	exec.Command("git", "-C", dir, "add", ".").Run()
	exec.Command("git", "-C", dir, "-c", "user.email=test@test.com", "-c", "user.name=Test", "commit", "-m", "init").Run()

	check := &schema.TinkitCheck{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		Repo: schema.RepoInfo{
			Path:      dir,
			CommitSHA: "abc123",
			Branch:    "main",
		},
		Applicability: map[string]schema.ApplicabilityEntry{
			"security":   {Status: schema.ApplicableNo},
			"secrets":    {Status: schema.ApplicableNo},
			"sca":        {Status: schema.ApplicableNo},
			"platforms":  {Status: schema.ApplicableNo},
			"db":         {Status: schema.ApplicableNo},
			"api":        {Status: schema.ApplicableNo},
			"call_graph": {Status: schema.ApplicableNo},
		},
	}

	cfg := config.DefaultConfig()
	cfg.Stages.Security = false
	cfg.Stages.Secrets = false
	cfg.Stages.SCA = false
	cfg.Stages.Platforms = false
	cfg.Stages.DB = false
	cfg.Stages.API = false
	cfg.Stages.CallGraph = false

	result, err := RunScan(dir, check, nil, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Manifest == nil {
		t.Fatal("expected manifest")
	}
	if result.Manifest.Categories["git_history"].Status != schema.StatusSucceeded {
		t.Error("expected git_history succeeded")
	}

	manifestPath := filepath.Join(dir, "tinkit.json")
	if _, err := os.Stat(manifestPath); err != nil {
		t.Error("expected tinkit.json to exist")
	}

	mdPath := filepath.Join(dir, "tinkit.md")
	if _, err := os.Stat(mdPath); err != nil {
		t.Error("expected tinkit.md to exist")
	}

	gitShardPath := filepath.Join(dir, ".tinkit", "latest", "git_history.json")
	if _, err := os.Stat(gitShardPath); err != nil {
		t.Error("expected git_history.json shard to exist")
	}
}

func TestScanStageError(t *testing.T) {
	err := &ScanStageError{
		Category: "security",
		Reason:   "semgrep not found",
	}
	if err.Error() != "stage security failed: semgrep not found" {
		t.Errorf("unexpected error message: %s", err.Error())
	}
}

func TestBuildManifest(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, ".tinkit"), 0755)

	check := &schema.TinkitCheck{
		Repo: schema.RepoInfo{Path: dir, CommitSHA: "abc123", Branch: "main"},
	}
	cfg := config.DefaultConfig()

	results := map[string]*adapters.CategoryResult{
		"git_history": {
			Category: "git_history",
			Status:   schema.StatusSucceeded,
			Commits:  []schema.Commit{{SHA: "abc", Message: "test"}},
		},
	}

	manifest, err := buildManifest("", check, cfg, results, nil, 7, nil, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if manifest.Categories["git_history"].TotalCommits != 1 {
		t.Errorf("expected 1 commit, got %d", manifest.Categories["git_history"].TotalCommits)
	}
	if manifest.Run.RunNumber != 7 {
		t.Errorf("expected run number 7, got %d", manifest.Run.RunNumber)
	}
}

// §6.2: the api category is described by an index and a shard list. It used to
// carry path=".tinkit/latest/api.json", a file the writer never creates.
func TestBuildManifest_APIEntryPointsAtIndexNotMissingFile(t *testing.T) {
	dir := t.TempDir()
	check := &schema.TinkitCheck{
		Repo: schema.RepoInfo{Path: dir, CommitSHA: "abc123", Branch: "main"},
		CodeOrganization: schema.CodeOrganization{
			Style: schema.StyleDomainOrganized,
			RecommendedGroupingStrategy: map[string]schema.GroupingStrategy{
				"api": schema.GroupByDirectoryPrefix,
			},
		},
	}
	cfg := config.DefaultConfig()

	endpoints := []schema.Endpoint{
		{Method: "POST", Path: "/auth/login", File: "auth/routes.py", Handler: "login"},
		{Method: "GET", Path: "/payments/list", File: "payments/routes.py", Handler: "list"},
	}
	results := map[string]*adapters.CategoryResult{
		"api": {Category: "api", Status: schema.StatusSucceeded, Endpoints: endpoints},
	}

	grouped := SelectAPIGrouping(endpoints, check.CodeOrganization)
	manifest, err := buildManifest("", check, cfg, results, nil, 1, grouped, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	api := manifest.Categories["api"]
	if api.Path != "" {
		t.Errorf("api should not claim a single shard file, got path %q", api.Path)
	}
	if api.Index != ".tinkit/latest/api/_index.json" {
		t.Errorf("unexpected index pointer: %q", api.Index)
	}
	if api.GroupedBy == "" {
		t.Error("grouped_by not populated")
	}
	if api.GroupingConfidence == "" {
		t.Error("grouping_confidence not populated")
	}
	if len(api.Shards) != 2 {
		t.Errorf("expected 2 shard names, got %v", api.Shards)
	}
}

// countTables used to sum len(s.Tables) over every TableSchema with no dedup.
// A Django/SQLAlchemy/Rails repo that also ships db/structure.sql declares the
// same logical table in both sources; the manifest is counts-and-pointers only
// (AGENTS.md §1), so the double-counted number IS the product.
func TestCountTables_DeduplicatesAcrossSources(t *testing.T) {
	t.Run("same table in two sources yields count 1", func(t *testing.T) {
		schemas := []schema.TableSchema{
			{Source: "models.py", Tables: []schema.Table{{Name: "users", Columns: []schema.Column{{Name: "id"}}}}},
			{Source: "db/schema.sql", Tables: []schema.Table{{Name: "users", Columns: []schema.Column{{Name: "id"}}}}},
		}
		got := countTables(schemas)
		if got != 1 {
			t.Errorf("countTables = %d, want 1 (same table from two sources must not double-count)", got)
		}
	})
	t.Run("distinct tables across sources are all counted", func(t *testing.T) {
		schemas := []schema.TableSchema{
			{Source: "models.py", Tables: []schema.Table{{Name: "users"}, {Name: "orders"}}},
			{Source: "db/schema.sql", Tables: []schema.Table{{Name: "users"}, {Name: "products"}}},
		}
		got := countTables(schemas)
		if got != 3 {
			t.Errorf("countTables = %d, want 3 (users, orders, products)", got)
		}
	})
	t.Run("no tables yields 0", func(t *testing.T) {
		got := countTables(nil)
		if got != 0 {
			t.Errorf("countTables = %d, want 0", got)
		}
	})
}

// The four statuses are unchanged by coverage: a compose-only repo still
// reports succeeded_empty, now with populated inputs_skipped.
func TestBuildManifest_ComposeOnlyStatusUnchanged(t *testing.T) {
	dir := t.TempDir()
	check := &schema.TinkitCheck{
		Repo: schema.RepoInfo{Path: dir, CommitSHA: "abc123", Branch: "main"},
	}
	cfg := config.DefaultConfig()

	results := map[string]*adapters.CategoryResult{
		"platforms": {
			Category: "platforms",
			Status:   schema.StatusSucceededEmpty,
			Coverage: &schema.Coverage{
				InputsPresent:  []string{"compose.yml"},
				InputsAnalyzed: []string{},
				InputsSkipped: []schema.SkippedInput{
					{Path: "compose.yml", Reason: "checkov 3.3.9 has no docker_compose framework"},
				},
			},
		},
	}

	manifest, err := buildManifest(dir, check, cfg, results, nil, 1, nil, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	platforms := manifest.Categories["platforms"]
	if platforms.Status != schema.StatusSucceededEmpty {
		t.Errorf("status should be succeeded_empty, got %q", platforms.Status)
	}
	if platforms.Coverage == nil {
		t.Fatal("expected coverage in manifest")
	}
	if len(platforms.Coverage.InputsSkipped) != 1 {
		t.Errorf("expected 1 skipped input, got %d", len(platforms.Coverage.InputsSkipped))
	}
}

// The summary's totals must equal the sum of the per-category totals in the
// same manifest — this is the invariant that prevents the summary from
// contradicting the categories it summarises.
func TestBuildManifest_SummaryTotalsMatchCategories(t *testing.T) {
	dir := t.TempDir()
	check := &schema.TinkitCheck{
		Stats: schema.RepoStats{TotalFiles: 42, TotalLOC: 1500},
		CodeOrganization: schema.CodeOrganization{
			Style: schema.StyleLayerOrganized,
		},
		Repo: schema.RepoInfo{Path: dir, CommitSHA: "abc123", Branch: "main"},
	}
	cfg := config.DefaultConfig()

	results := map[string]*adapters.CategoryResult{
		"security": {
			Category: "security",
			Status:   schema.StatusSucceeded,
			Findings: []schema.Finding{
				{Severity: "high"},
				{Severity: "medium"},
				{Severity: "low"},
			},
		},
		"secrets": {
			Category: "secrets",
			Status:   schema.StatusSucceededEmpty,
		},
		"platforms": {
			Category:    "platforms",
			Status:      schema.StatusSucceeded,
			IaCFindings: []schema.Finding{{Severity: "medium"}},
		},
		"dependencies": {
			Category: "dependencies",
			Status:   schema.StatusSucceeded,
			Packages: []schema.Package{
				{Name: "a", Vulnerabilities: []schema.Vulnerability{{Severity: "high"}, {Severity: "low"}}},
				{Name: "b", Vulnerabilities: []schema.Vulnerability{{Severity: "medium"}}},
			},
		},
		"api": {
			Category:  "api",
			Status:    schema.StatusSucceeded,
			Endpoints: []schema.Endpoint{{Path: "/a"}, {Path: "/b"}, {Path: "/c"}},
		},
		"database": {
			Category: "database",
			Status:   schema.StatusSucceeded,
			Schemas: []schema.TableSchema{
				{Tables: []schema.Table{{Name: "users"}, {Name: "orders"}}},
			},
		},
		"git_history": {
			Category: "git_history",
			Status:   schema.StatusSucceeded,
			Commits:  []schema.Commit{{SHA: "a"}, {SHA: "b"}, {SHA: "c"}, {SHA: "d"}},
		},
		"call_graph": {
			Category: "call_graph",
			Status:   schema.StatusSucceededEmpty,
		},
	}

	manifest, err := buildManifest(dir, check, cfg, results, nil, 1, nil, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if manifest.Summary == nil {
		t.Fatal("summary should not be nil")
	}

	// summary.total_findings == sum of category total_findings
	var catTotalFindings int
	for _, info := range manifest.Categories {
		catTotalFindings += info.TotalFindings
	}
	if manifest.Summary.TotalFindings != catTotalFindings {
		t.Errorf("summary.total_findings=%d but sum of categories=%d",
			manifest.Summary.TotalFindings, catTotalFindings)
	}

	// summary.total_packages == categories.dependencies.total_packages
	if manifest.Summary.TotalPackages != manifest.Categories["dependencies"].TotalPackages {
		t.Errorf("summary.total_packages=%d but dependencies.total_packages=%d",
			manifest.Summary.TotalPackages, manifest.Categories["dependencies"].TotalPackages)
	}

	// summary.total_endpoints == categories.api.total_endpoints
	if manifest.Summary.TotalEndpoints != manifest.Categories["api"].TotalEndpoints {
		t.Errorf("summary.total_endpoints=%d but api.total_endpoints=%d",
			manifest.Summary.TotalEndpoints, manifest.Categories["api"].TotalEndpoints)
	}

	// summary.total_tables == categories.database.total_tables
	if manifest.Summary.TotalTables != manifest.Categories["database"].TotalTables {
		t.Errorf("summary.total_tables=%d but database.total_tables=%d",
			manifest.Summary.TotalTables, manifest.Categories["database"].TotalTables)
	}

	// summary.total_commits_captured == categories.git_history.total_commits_captured
	if manifest.Summary.TotalCommits != manifest.Categories["git_history"].TotalCommits {
		t.Errorf("summary.total_commits_captured=%d but git_history.total_commits_captured=%d",
			manifest.Summary.TotalCommits, manifest.Categories["git_history"].TotalCommits)
	}
}

// findings_by_severity must sum to total_findings: no bucket is unaccounted
// for and none is counted twice.
func TestBuildManifest_SummaryFindingsBySeveritySumsCorrectly(t *testing.T) {
	dir := t.TempDir()
	check := &schema.TinkitCheck{
		Repo: schema.RepoInfo{Path: dir, CommitSHA: "abc123", Branch: "main"},
	}
	cfg := config.DefaultConfig()

	results := map[string]*adapters.CategoryResult{
		"security": {
			Category: "security",
			Status:   schema.StatusSucceeded,
			Findings: []schema.Finding{
				{Severity: "high"}, {Severity: "high"}, {Severity: "medium"},
			},
		},
		"dependencies": {
			Category: "dependencies",
			Status:   schema.StatusSucceeded,
			Packages: []schema.Package{
				{Vulnerabilities: []schema.Vulnerability{{Severity: "high"}, {Severity: "low"}, {Severity: "low"}}},
			},
		},
	}

	manifest, err := buildManifest(dir, check, cfg, results, nil, 1, nil, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var severitySum int
	for _, n := range manifest.Summary.BySeverity {
		severitySum += n
	}
	if severitySum != manifest.Summary.TotalFindings {
		t.Errorf("findings_by_severity sums to %d but total_findings=%d",
			severitySum, manifest.Summary.TotalFindings)
	}

	if manifest.Summary.BySeverity["high"] != 3 {
		t.Errorf("expected 3 high, got %d", manifest.Summary.BySeverity["high"])
	}
	if manifest.Summary.BySeverity["medium"] != 1 {
		t.Errorf("expected 1 medium, got %d", manifest.Summary.BySeverity["medium"])
	}
	if manifest.Summary.BySeverity["low"] != 2 {
		t.Errorf("expected 2 low, got %d", manifest.Summary.BySeverity["low"])
	}
}

// A manifest built from an empty run must serialise a valid summary rather
// than null — an omitempty pointer that never gets populated would leave the
// key absent, but the summary should always be present even when the repo is
// trivial.
func TestBuildManifest_EmptyRunValidSummary(t *testing.T) {
	dir := t.TempDir()
	check := &schema.TinkitCheck{
		Stats: schema.RepoStats{TotalFiles: 0, TotalLOC: 0},
		Repo:  schema.RepoInfo{Path: dir, CommitSHA: "abc123", Branch: "main"},
	}
	cfg := config.DefaultConfig()

	manifest, err := buildManifest(dir, check, cfg, nil, nil, 1, nil, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if manifest.Summary == nil {
		t.Fatal("summary must not be nil even for an empty run")
	}

	// Must round-trip through JSON without error and without the key vanishing.
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if _, ok := m["summary"]; !ok {
		t.Error("summary key must be present in serialised manifest")
	}
}

// TruffleHog does not grade secrets, so a secret finding arrives with an
// empty Severity. Bucketing it under the empty string put a findings_by_severity
// key of "" in the manifest -- output a consumer has to special-case before it
// can read the block at all.
func TestSummarySeverityBucketsUnknown(t *testing.T) {
	check := &schema.TinkitCheck{}
	results := map[string]*adapters.CategoryResult{
		"secrets": {
			Category: "secrets",
			Status:   schema.StatusSucceeded,
			Findings: []schema.Finding{{RuleID: "AWS"}},
		},
		"security": {
			Category: "security",
			Status:   schema.StatusSucceeded,
			Findings: []schema.Finding{{RuleID: "x", Severity: "high"}},
		},
	}
	summary := buildSummary(check, results, map[string]schema.CategoryInfo{})
	if _, bad := summary.BySeverity[""]; bad {
		t.Errorf("findings_by_severity must not carry an empty key, got %v", summary.BySeverity)
	}
	if summary.BySeverity["unknown"] != 1 {
		t.Errorf("ungraded finding should bucket as unknown, got %v", summary.BySeverity)
	}
	if summary.TotalFindings != 2 {
		t.Errorf("total_findings = %d, want 2", summary.TotalFindings)
	}
}

// A category with fewer records than defaultShardSize must write a single
// file and leave Shards/Index empty in the manifest. This is the baseline
// that must hold for small repositories.
func TestCategorySharding_UnderThresholdWritesSingleFile(t *testing.T) {
	dir := t.TempDir()
	latestDir := filepath.Join(dir, ".tinkit", "latest")
	os.MkdirAll(latestDir, 0755)

	// 5 findings is well under defaultShardSize (100).
	findings := make([]schema.Finding, 5)
	for i := range findings {
		findings[i] = schema.Finding{
			ID:        fmt.Sprintf("finding-%02d", i),
			RuleID:    "test-rule",
			File:      fmt.Sprintf("file%d.py", i),
			LineStart: i + 1,
		}
	}

	results := map[string]*adapters.CategoryResult{
		"security": {
			Category: "security",
			Status:   schema.StatusSucceeded,
			Findings: findings,
		},
	}

	if err := writeCategoryShards(latestDir, results, nil); err != nil {
		t.Fatalf("writeCategoryShards: %v", err)
	}

	// Must write a single security.json, not a directory.
	singleFile := filepath.Join(latestDir, "security.json")
	if _, err := os.Stat(singleFile); err != nil {
		t.Fatalf("expected security.json to exist: %v", err)
	}
	indexFile := filepath.Join(latestDir, "security", "_index.json")
	if _, err := os.Stat(indexFile); err == nil {
		t.Error("security/_index.json must not exist when under threshold")
	}

	// Manifest must not set Shards/Index for an unsharded category.
	check := &schema.TinkitCheck{
		Repo: schema.RepoInfo{Path: dir, CommitSHA: "abc", Branch: "main"},
	}
	cfg := config.DefaultConfig()
	manifest, err := buildManifest(dir, check, cfg, results, nil, 1, nil, 0)
	if err != nil {
		t.Fatalf("buildManifest: %v", err)
	}
	info := manifest.Categories["security"]
	if info.Path == "" {
		t.Error("unsharded security must have a Path")
	}
	if info.Index != "" {
		t.Errorf("unsharded security must not have Index, got %q", info.Index)
	}
	if len(info.Shards) != 0 {
		t.Errorf("unsharded security must not have Shards, got %v", info.Shards)
	}
}

// A category with more records than defaultShardSize must write an index
// plus shards, and the shards must contain exactly the original records
// with none duplicated or lost.
func TestCategorySharding_OverThresholdWritesIndexAndShards(t *testing.T) {
	dir := t.TempDir()
	latestDir := filepath.Join(dir, ".tinkit", "latest")
	os.MkdirAll(latestDir, 0755)

	// 250 findings exceeds defaultShardSize (100), producing 3 shards.
	totalFindings := 250
	findings := make([]schema.Finding, totalFindings)
	for i := range findings {
		findings[i] = schema.Finding{
			ID:        fmt.Sprintf("finding-%03d", i),
			RuleID:    "test-rule",
			File:      fmt.Sprintf("file%d.py", i),
			LineStart: i + 1,
		}
	}

	results := map[string]*adapters.CategoryResult{
		"security": {
			Category: "security",
			Status:   schema.StatusSucceeded,
			Findings: findings,
		},
	}

	if err := writeCategoryShards(latestDir, results, nil); err != nil {
		t.Fatalf("writeCategoryShards: %v", err)
	}

	// Must not write a single security.json.
	singleFile := filepath.Join(latestDir, "security.json")
	if _, err := os.Stat(singleFile); err == nil {
		t.Error("security.json must not exist when over threshold")
	}

	// Must write security/_index.json.
	indexFile := filepath.Join(latestDir, "security", "_index.json")
	data, err := os.ReadFile(indexFile)
	if err != nil {
		t.Fatalf("reading index: %v", err)
	}

	var index schema.CategoryIndex
	if err := json.Unmarshal(data, &index); err != nil {
		t.Fatalf("unmarshal index: %v", err)
	}
	if index.TotalRecords != totalFindings {
		t.Errorf("index.TotalRecords = %d, want %d", index.TotalRecords, totalFindings)
	}
	if len(index.Shards) != 3 {
		t.Fatalf("expected 3 shards, got %d", len(index.Shards))
	}

	// Reassemble all records from shards and verify none are lost or duplicated.
	var reassembled []schema.Finding
	for _, ref := range index.Shards {
		shardPath := filepath.Join(latestDir, "security", ref.Path)
		shardData, err := os.ReadFile(shardPath)
		if err != nil {
			t.Fatalf("reading shard %s: %v", ref.Name, err)
		}
		var shard schema.CategoryShard
		if err := json.Unmarshal(shardData, &shard); err != nil {
			t.Fatalf("unmarshal shard %s: %v", ref.Name, err)
		}
		if ref.Count != len(shard.Findings) {
			t.Errorf("shard %s: index says %d records, shard has %d", ref.Name, ref.Count, len(shard.Findings))
		}
		reassembled = append(reassembled, shard.Findings...)
	}
	if len(reassembled) != totalFindings {
		t.Errorf("reassembled %d findings, want %d", len(reassembled), totalFindings)
	}

	// Manifest must point at the index and name every shard.
	check := &schema.TinkitCheck{
		Repo: schema.RepoInfo{Path: dir, CommitSHA: "abc", Branch: "main"},
	}
	cfg := config.DefaultConfig()
	manifest, err := buildManifest(dir, check, cfg, results, nil, 1, nil, 0)
	if err != nil {
		t.Fatalf("buildManifest: %v", err)
	}
	info := manifest.Categories["security"]
	if info.Path != "" {
		t.Errorf("sharded security must not have Path, got %q", info.Path)
	}
	if info.Index != ".tinkit/latest/security/_index.json" {
		t.Errorf("Index = %q, want .tinkit/latest/security/_index.json", info.Index)
	}
	if len(info.Shards) != 3 {
		t.Errorf("Shards = %v, want 3 entries", info.Shards)
	}
}

// Shard boundaries must be deterministic: two builds from the same input
// must produce byte-identical shard trees.
func TestCategorySharding_DeterministicAcrossBuilds(t *testing.T) {
	makeResults := func() map[string]*adapters.CategoryResult {
		findings := make([]schema.Finding, 150)
		for i := range findings {
			// Deliberately unsorted input — the shuffler must sort before paging.
			findings[i] = schema.Finding{
				ID:        fmt.Sprintf("finding-%03d", 149-i),
				RuleID:    "test-rule",
				File:      fmt.Sprintf("file%d.py", 149-i),
				LineStart: 149 - i + 1,
			}
		}
		return map[string]*adapters.CategoryResult{
			"security": {
				Category: "security",
				Status:   schema.StatusSucceeded,
				Findings: findings,
			},
		}
	}

	dir1 := t.TempDir()
	os.MkdirAll(filepath.Join(dir1, ".tinkit", "latest"), 0755)
	if err := writeCategoryShards(filepath.Join(dir1, ".tinkit", "latest"), makeResults(), nil); err != nil {
		t.Fatalf("build 1: %v", err)
	}

	dir2 := t.TempDir()
	os.MkdirAll(filepath.Join(dir2, ".tinkit", "latest"), 0755)
	if err := writeCategoryShards(filepath.Join(dir2, ".tinkit", "latest"), makeResults(), nil); err != nil {
		t.Fatalf("build 2: %v", err)
	}

	// Compare every file in the two shard trees.
	err := filepath.Walk(filepath.Join(dir1, ".tinkit", "latest", "security"), func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(filepath.Join(dir1, ".tinkit", "latest"), path)
		other := filepath.Join(dir2, ".tinkit", "latest", rel)
		a, err1 := os.ReadFile(path)
		b, err2 := os.ReadFile(other)
		if err1 != nil || err2 != nil {
			t.Errorf("reading %s: %v / %v", rel, err1, err2)
			return nil
		}
		if string(a) != string(b) {
			t.Errorf("non-deterministic output in %s", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
}

// Every category that shards must produce manifest fields that agree with
// what is on disk: the shard names in the manifest must match the index,
// and the index must match the files in the shards directory.
func TestCategorySharding_ManifestAgreesWithDisk(t *testing.T) {
	categories := []struct {
		name       string
		makeResult func() *adapters.CategoryResult
	}{
		{
			name: "security",
			makeResult: func() *adapters.CategoryResult {
				findings := make([]schema.Finding, 120)
				for i := range findings {
					findings[i] = schema.Finding{ID: fmt.Sprintf("f-%03d", i), RuleID: "r", File: "x.py", LineStart: i}
				}
				return &adapters.CategoryResult{Category: "security", Status: schema.StatusSucceeded, Findings: findings}
			},
		},
		{
			name: "dependencies",
			makeResult: func() *adapters.CategoryResult {
				packages := make([]schema.Package, 110)
				for i := range packages {
					packages[i] = schema.Package{Name: fmt.Sprintf("pkg-%03d", i), Version: "1.0", Ecosystem: "npm"}
				}
				return &adapters.CategoryResult{Category: "dependencies", Status: schema.StatusSucceeded, Packages: packages}
			},
		},
		{
			name: "platforms",
			makeResult: func() *adapters.CategoryResult {
				findings := make([]schema.Finding, 105)
				for i := range findings {
					findings[i] = schema.Finding{ID: fmt.Sprintf("f-%03d", i), RuleID: "r", File: "x.tf", LineStart: i}
				}
				return &adapters.CategoryResult{Category: "platforms", Status: schema.StatusSucceeded, IaCFindings: findings, Platforms: []string{"aws"}}
			},
		},
		{
			name: "database",
			makeResult: func() *adapters.CategoryResult {
				schemas := make([]schema.TableSchema, 115)
				for i := range schemas {
					schemas[i] = schema.TableSchema{Source: fmt.Sprintf("src-%03d", i), Tables: []schema.Table{{Name: "t"}}}
				}
				return &adapters.CategoryResult{Category: "database", Status: schema.StatusSucceeded, Schemas: schemas}
			},
		},
		{
			name: "call_graph",
			makeResult: func() *adapters.CategoryResult {
				edges := make([]schema.CallEdge, 130)
				for i := range edges {
					edges[i] = schema.CallEdge{From: fmt.Sprintf("a-%03d", i), To: fmt.Sprintf("b-%03d", i)}
				}
				return &adapters.CategoryResult{Category: "call_graph", Status: schema.StatusSucceeded, Edges: edges}
			},
		},
		{
			name: "git_history",
			makeResult: func() *adapters.CategoryResult {
				commits := make([]schema.Commit, 125)
				for i := range commits {
					commits[i] = schema.Commit{SHA: fmt.Sprintf("sha-%03d", i), Message: "msg"}
				}
				return &adapters.CategoryResult{Category: "git_history", Status: schema.StatusSucceeded, Commits: commits}
			},
		},
	}

	for _, tc := range categories {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			latestDir := filepath.Join(dir, ".tinkit", "latest")
			os.MkdirAll(latestDir, 0755)

			result := tc.makeResult()
			results := map[string]*adapters.CategoryResult{tc.name: result}

			if err := writeCategoryShards(latestDir, results, nil); err != nil {
				t.Fatalf("writeCategoryShards: %v", err)
			}

			check := &schema.TinkitCheck{
				Repo: schema.RepoInfo{Path: dir, CommitSHA: "abc", Branch: "main"},
			}
			cfg := config.DefaultConfig()
			manifest, err := buildManifest(dir, check, cfg, results, nil, 1, nil, 0)
			if err != nil {
				t.Fatalf("buildManifest: %v", err)
			}

			info := manifest.Categories[tc.name]
			if info.Index == "" {
				t.Fatal("sharded category must have Index in manifest")
			}
			if len(info.Shards) == 0 {
				t.Fatal("sharded category must have Shards in manifest")
			}

			// Read the on-disk index and verify shard names match.
			indexRel := strings.TrimPrefix(info.Index, ".tinkit/latest/")
			indexData, err := os.ReadFile(filepath.Join(latestDir, indexRel))
			if err != nil {
				t.Fatalf("reading index: %v", err)
			}
			var index schema.CategoryIndex
			if err := json.Unmarshal(indexData, &index); err != nil {
				t.Fatalf("unmarshal index: %v", err)
			}

			if len(index.Shards) != len(info.Shards) {
				t.Errorf("manifest has %d shards, index has %d", len(info.Shards), len(index.Shards))
			}
			for i, ref := range index.Shards {
				if i < len(info.Shards) && ref.Name != info.Shards[i] {
					t.Errorf("shard[%d]: manifest=%q index=%q", i, info.Shards[i], ref.Name)
				}
				// Verify the shard file exists on disk.
				shardPath := filepath.Join(latestDir, tc.name, ref.Path)
				if _, err := os.Stat(shardPath); err != nil {
					t.Errorf("shard file %s missing: %v", ref.Path, err)
				}
			}
		})
	}
}

// autoConcurrency scales with the machine but never drops below the 4 this
// returned unconditionally before it looked at the machine at all.
//
// The upper bound is max(4, NumCPU), not NumCPU: asserting it never exceeds
// the CPU count would fail on a two-core CI runner, where the floor is
// deliberately in play. Stages spend nearly all their time waiting on a
// subprocess, so four in flight on two cores is not the constraint.
func TestAutoConcurrency(t *testing.T) {
	got := autoConcurrency()
	if got < 4 {
		t.Errorf("autoConcurrency() = %d, want at least the previous default of 4", got)
	}
	upper := runtime.NumCPU()
	if upper < 4 {
		upper = 4
	}
	if got > upper {
		t.Errorf("autoConcurrency() = %d exceeds max(4, NumCPU()) = %d", got, upper)
	}
}
