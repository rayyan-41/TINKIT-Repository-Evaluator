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
			"security":   {Status: schema.StatusNotApplicable},
			"secrets":    {Status: schema.StatusNotApplicable},
			"sca":        {Status: schema.StatusNotApplicable},
			"platforms":  {Status: schema.StatusNotApplicable},
			"db":         {Status: schema.StatusNotApplicable},
			"api":        {Status: schema.StatusNotApplicable},
			"call_graph": {Status: schema.StatusNotApplicable},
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

	manifest, err := buildManifest(check, cfg, results, nil, 7, nil, 0)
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
	manifest, err := buildManifest(check, cfg, results, nil, 1, grouped, 0)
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
