package engine

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/config"
	"github.com/rayyan-41/Tinkit/internal/schema"
)

func TestRunCheck_PythonFastAPI(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "main.py"), []byte("from fastapi import FastAPI\napp = FastAPI()\n"), 0644)
	os.WriteFile(filepath.Join(dir, "requirements.txt"), []byte("fastapi\n"), 0644)

	cfg := config.DefaultConfig()
	check, err := RunCheck(dir, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if check.Stats.TotalFiles == 0 {
		t.Error("expected files found")
	}
	if check.Stats.TotalLOC == 0 {
		t.Error("expected LOC > 0")
	}
	if check.Repo.Path == "" {
		t.Error("expected repo path")
	}
	if check.CodeOrganization.Style == "" {
		t.Error("expected code organization style")
	}
	if check.Applicability == nil {
		t.Error("expected applicability map")
	}
	if check.Estimate.RecommendedMode == "" {
		t.Error("expected recommended mode")
	}
}

// A repo whose only infrastructure file is compose.yml (the current Compose
// Spec filename, preferred since Compose V2) must not be told it has no IaC.
// Before the Dockerfile rule in iac.yaml gained compose.yml/compose.yaml
// signals, this fixture reported platforms as not_applicable — "no IaC files
// detected" — which was false: the repo has IaC, checkov just has no
// docker-compose framework to run against it (verified against the real
// checkov 3.3.9 binary), so the honest status is applicable/succeeded_empty,
// not not_applicable.
func TestRunCheck_ComposeOnly_PlatformsApplicable(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "compose.yml"), []byte("services:\n  web:\n    image: nginx\n"), 0644)

	cfg := config.DefaultConfig()
	check, err := RunCheck(dir, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	entry, ok := check.Applicability["platforms"]
	if !ok {
		t.Fatal("expected \"platforms\" entry in applicability map")
	}
	if entry.Status != schema.ApplicableYes {
		t.Errorf("expected platforms applicable, got %q (reason: %q)", entry.Status, entry.Reason)
	}
}

// compose.yml is a Docker Compose file, not a Dockerfile. Before the iac.yaml
// rule split, compose signals were bundled into the "Dockerfile" rule, so a
// compose-only repo emitted frameworks_detected: {"name":"Dockerfile"} -- the
// signals contradicted the name in the same object. The fix splits compose into
// its own "Docker Compose" rule; this test asserts the old fiction is gone.
func TestRunCheck_ComposeOnly_DoesNotClaimDockerfile(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "compose.yml"), []byte("services:\n  web:\n    image: nginx\n"), 0644)

	cfg := config.DefaultConfig()
	check, err := RunCheck(dir, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if check.FrameworksDetected == nil {
		t.Fatal("expected frameworks_detected")
	}
	for _, fw := range check.FrameworksDetected {
		if fw.Name == "Dockerfile" {
			// A compose-only repo must not claim Dockerfile; the compose
			// signals now live in a separate "Docker Compose" rule.
			t.Errorf("compose-only repo incorrectly claims framework %q", fw.Name)
		}
	}
	// Positive assertion: the "Docker Compose" rule must have fired.
	found := false
	for _, fw := range check.FrameworksDetected {
		if fw.Name == "Docker Compose" {
			found = true
		}
	}
	if !found {
		t.Error("expected framework \"Docker Compose\" in frameworks_detected for a compose-only repo")
	}
}

func TestRunCheck_EmptyRepo(t *testing.T) {
	dir := t.TempDir()
	cfg := config.DefaultConfig()
	check, err := RunCheck(dir, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if check.Stats.TotalFiles != 0 {
		t.Errorf("expected 0 files, got %d", check.Stats.TotalFiles)
	}
}

func TestRunCheck_WithCustomDetectors(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "billing"), 0755)
	os.WriteFile(filepath.Join(dir, "billing", "invoice.py"), []byte("def create_invoice():\n    pass\n"), 0644)

	cfg := config.DefaultConfig()
	cfg.CustomDetectors = []config.CustomDetector{
		{
			Name:        "billing-domain",
			Category:    "api",
			GrepPattern: "billing|invoice",
			MatchType:   "filename_stem",
		},
	}

	check, err := RunCheck(dir, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if check.CodeOrganization.Style == "" {
		t.Error("expected code organization style")
	}
}

func TestComputeStats(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "app.py"), []byte("line1\nline2\nline3\n"), 0644)
	os.WriteFile(filepath.Join(dir, "main.js"), []byte("console.log('hi')\n"), 0644)

	stats, err := computeStats(dir, repoExcluder(nil))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stats.TotalFiles != 2 {
		t.Errorf("expected 2 files, got %d", stats.TotalFiles)
	}
	if stats.TotalLOC == 0 {
		t.Error("expected LOC > 0")
	}
	if len(stats.Languages) == 0 {
		t.Error("expected languages detected")
	}
}

func TestComputeEstimate(t *testing.T) {
	stats := schema.RepoStats{TotalLOC: 50000}
	est := computeEstimate(stats)
	if est.RecommendedMode != "complete" {
		t.Errorf("expected 'complete' for small repo, got %q", est.RecommendedMode)
	}

	stats = schema.RepoStats{TotalLOC: 600000}
	est = computeEstimate(stats)
	if est.RecommendedMode != "fast" {
		t.Errorf("expected 'fast' for large repo, got %q", est.RecommendedMode)
	}
}
