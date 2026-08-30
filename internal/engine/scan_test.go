package engine

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
