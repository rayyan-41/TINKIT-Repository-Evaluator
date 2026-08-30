package engine

import (
	"os"
	"os/exec"
	"path/filepath"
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
