package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/config"
	"github.com/rayyan-41/Tinkit/internal/schema"
)

func TestCheck_PythonFastAPI(t *testing.T) {
	fixturePath := requireFixture(t, "fixture-python-fastapi")

	cfg := config.DefaultConfig()
	check, err := RunCheck(fixturePath, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if check.Stats.TotalFiles == 0 {
		t.Error("expected files detected")
	}

	if check.CodeOrganization.Style != schema.StyleDomainOrganized {
		t.Errorf("expected domain_organized, got %s", check.CodeOrganization.Style)
	}

	foundPython := false
	for _, lang := range check.Stats.Languages {
		if lang.Name == "Python" {
			foundPython = true
		}
	}
	if !foundPython {
		t.Error("expected Python detected")
	}

	if check.Applicability["security"].Status != schema.StatusSucceeded {
		t.Error("expected security applicable")
	}
	if check.Applicability["secrets"].Status != schema.StatusSucceeded {
		t.Error("expected secrets applicable")
	}
	if check.Applicability["sca"].Status != schema.StatusSucceeded {
		t.Error("expected sca applicable")
	}
	if check.Applicability["platforms"].Status != schema.StatusSucceeded {
		t.Error("expected platforms applicable (Dockerfile)")
	}
	if check.Applicability["db"].Status != schema.StatusSucceeded {
		t.Error("expected db applicable (SQLAlchemy)")
	}
	if check.Applicability["api"].Status != schema.StatusSucceeded {
		t.Error("expected api applicable (FastAPI)")
	}
}

func TestCheck_NodeExpress(t *testing.T) {
	fixturePath := requireFixture(t, "fixture-node-express")

	cfg := config.DefaultConfig()
	check, err := RunCheck(fixturePath, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// This test previously asserted only TotalFiles > 0 and that secrets was
	// applicable -- both true of any repo whatsoever. It passed for months
	// while Express went undetected, because the Express rule's pattern
	// `require('express')` was compiled as a regex and matched nothing.
	requireFramework(t, check, "Express", "api")
	requireFramework(t, check, "Prisma", "db")

	if check.Applicability["api"].Status != schema.StatusSucceeded {
		t.Errorf("expected api applicable with Express detected, got %s",
			check.Applicability["api"].Status)
	}

	// One package.json must not report three package managers at once.
	requireFramework(t, check, "npm", "sca")
	requireNoFramework(t, check, "yarn")
	requireNoFramework(t, check, "pnpm")
}

func TestCheck_GoPlain(t *testing.T) {
	fixturePath := requireFixture(t, "fixture-go-plain")

	cfg := config.DefaultConfig()
	check, err := RunCheck(fixturePath, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	foundGo := false
	for _, lang := range check.Stats.Languages {
		if lang.Name == "Go" {
			foundGo = true
		}
	}
	if !foundGo {
		t.Error("expected Go detected")
	}

	if check.Applicability["api"].Status != schema.StatusNotApplicable {
		t.Error("expected api not applicable (no framework)")
	}
	if check.Applicability["db"].Status != schema.StatusNotApplicable {
		t.Error("expected db not applicable (no ORM)")
	}
}

func TestCheck_TerraformOnly(t *testing.T) {
	fixturePath := requireFixture(t, "fixture-terraform-only")

	cfg := config.DefaultConfig()
	check, err := RunCheck(fixturePath, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if check.Applicability["platforms"].Status != schema.StatusSucceeded {
		t.Error("expected platforms applicable (Terraform)")
	}
	if check.Applicability["api"].Status != schema.StatusNotApplicable {
		t.Error("expected api not applicable (no app code)")
	}
	if check.Applicability["db"].Status != schema.StatusNotApplicable {
		t.Error("expected db not applicable (no ORM)")
	}
}

func TestCheck_LegacyLayered(t *testing.T) {
	fixturePath := requireFixture(t, "fixture-legacy-layered")

	cfg := config.DefaultConfig()
	check, err := RunCheck(fixturePath, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if check.CodeOrganization.Style != schema.StyleLayerOrganized {
		t.Errorf("expected layer_organized, got %s", check.CodeOrganization.Style)
	}

	if check.CodeOrganization.Confidence != schema.ConfidenceHigh {
		t.Errorf("expected high confidence, got %s", check.CodeOrganization.Confidence)
	}

	if check.CodeOrganization.RecommendedGroupingStrategy["api"] != schema.GroupByFilenameStem {
		t.Errorf("expected filename_stem_cluster for api, got %s",
			check.CodeOrganization.RecommendedGroupingStrategy["api"])
	}
}

func TestCheck_StrayManagePy(t *testing.T) {
	fixturePath := requireFixture(t, "fixture-stray-manage")

	cfg := config.DefaultConfig()
	check, err := RunCheck(fixturePath, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// The whole point of this §14 fixture: a stray manage.py in a subdirectory
	// must not make this look like a Django project. The test used to assert
	// only that api and security were applicable -- satisfied by the FastAPI
	// also present -- and never checked Django at all. Django *was* being
	// detected, because any non-zero signal score counted as a detection.
	requireNoFramework(t, check, "Django")

	requireFramework(t, check, "FastAPI", "api")
	if check.Applicability["api"].Status != schema.StatusSucceeded {
		t.Error("expected api applicable (FastAPI detected)")
	}
	if check.Applicability["security"].Status != schema.StatusSucceeded {
		t.Error("expected security applicable")
	}
}

// The layer-noun dictionary is an internal input to structural classification.
// It leaked into frameworks_detected, so this fixture reported `controllers`,
// `services`, `models` and `views` as detected frameworks.
func TestCheck_LayerNounsAreNotFrameworks(t *testing.T) {
	fixturePath := requireFixture(t, "fixture-legacy-layered")

	check, err := RunCheck(fixturePath, config.DefaultConfig())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, noun := range []string{"controllers", "services", "models", "views", "repositories"} {
		requireNoFramework(t, check, noun)
	}

	// The classification that consumes those nouns must still work.
	if check.CodeOrganization.Style != schema.StyleLayerOrganized {
		t.Errorf("expected layer_organized, got %s", check.CodeOrganization.Style)
	}
}

// Every detection carries its rule's own category. They were all hardcoded to
// "api", so a consumer reading frameworks_detected saw languages, package
// managers and Dockerfiles all claiming to be web frameworks.
func TestCheck_FrameworkCategoriesAreReal(t *testing.T) {
	fixturePath := requireFixture(t, "fixture-python-fastapi")

	check, err := RunCheck(fixturePath, config.DefaultConfig())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := map[string]string{
		"FastAPI":    "api",
		"SQLAlchemy": "db",
		"Python":     "language",
		"pip":        "sca",
		"Dockerfile": "platforms",
	}

	got := map[string]string{}
	for _, f := range check.FrameworksDetected {
		got[f.Name] = f.Category
	}

	for name, category := range want {
		if got[name] != category {
			t.Errorf("%s: category %q, want %q", name, got[name], category)
		}
	}
}

func TestCheck_EmptyRepo(t *testing.T) {
	dir := t.TempDir()
	cfg := config.DefaultConfig()

	check, err := RunCheck(dir, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if check.Stats.TotalFiles != 0 {
		t.Errorf("expected 0 files, got %d", check.Stats.TotalFiles)
	}

	if check.CodeOrganization.Style != schema.StyleFlat {
		t.Errorf("expected flat, got %s", check.CodeOrganization.Style)
	}
}

func TestDeterminism_CheckOutput(t *testing.T) {
	fixturePath := requireFixture(t, "fixture-python-fastapi")

	cfg := config.DefaultConfig()

	check1, err := RunCheck(fixturePath, cfg)
	if err != nil {
		t.Fatalf("run 1 error: %v", err)
	}

	check2, err := RunCheck(fixturePath, cfg)
	if err != nil {
		t.Fatalf("run 2 error: %v", err)
	}

	if check1.Stats.TotalFiles != check2.Stats.TotalFiles {
		t.Errorf("TotalFiles mismatch: %d vs %d", check1.Stats.TotalFiles, check2.Stats.TotalFiles)
	}
	if check1.Stats.TotalLOC != check2.Stats.TotalLOC {
		t.Errorf("TotalLOC mismatch: %d vs %d", check1.Stats.TotalLOC, check2.Stats.TotalLOC)
	}
	if check1.CodeOrganization.Style != check2.CodeOrganization.Style {
		t.Errorf("CodeOrganization.Style mismatch: %s vs %s", check1.CodeOrganization.Style, check2.CodeOrganization.Style)
	}
	if check1.Repo.CommitSHA != check2.Repo.CommitSHA {
		t.Errorf("CommitSHA mismatch: %s vs %s", check1.Repo.CommitSHA, check2.Repo.CommitSHA)
	}

	for cat := range check1.Applicability {
		if check1.Applicability[cat].Status != check2.Applicability[cat].Status {
			t.Errorf("Applicability[%s] status mismatch: %s vs %s", cat, check1.Applicability[cat].Status, check2.Applicability[cat].Status)
		}
	}
}

// §2.1 makes determinism a hard constraint and §14 asks that every output file
// be diffed field-for-field, excluding only generated_at, duration_ms and
// duration_seconds.
//
// The test above compares four scalars and a set of statuses. That is not the
// same thing: frameworks_detected was built by ranging over a map, so five
// runs on an unchanged repo produced five different orderings, and nothing
// noticed. This serializes the whole document.
func TestDeterminism_CheckOutputIsByteIdentical(t *testing.T) {
	fixturePath := requireFixture(t, "fixture-python-fastapi")
	cfg := config.DefaultConfig()

	const runs = 5
	var first string

	for i := 0; i < runs; i++ {
		check, err := RunCheck(fixturePath, cfg)
		if err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}

		// The excluded-fields list from §14, and the run-scoped id.
		check.GeneratedAt = ""
		check.DurationMs = 0
		check.CheckID = ""

		data, err := json.MarshalIndent(check, "", "  ")
		if err != nil {
			t.Fatalf("run %d: marshal: %v", i+1, err)
		}

		if i == 0 {
			first = string(data)
			continue
		}
		if string(data) != first {
			t.Fatalf("run %d differs from run 1:\n--- run 1 ---\n%s\n--- run %d ---\n%s",
				i+1, first, i+1, string(data))
		}
	}
}

// requireFixture fails rather than skipping. Every fixture test opened with
// t.Skip("fixture not found"), so a moved or renamed fixture turned the whole
// suite green by default instead of failing.
func requireFixture(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join("..", "..", "fixtures", name)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("fixture %s is missing at %s: %v", name, path, err)
	}
	return path
}

func requireFramework(t *testing.T, check *schema.TinkitCheck, name, category string) {
	t.Helper()
	for _, f := range check.FrameworksDetected {
		if f.Name == name {
			if category != "" && f.Category != category {
				t.Errorf("%s detected with category %q, want %q", name, f.Category, category)
			}
			return
		}
	}
	t.Errorf("expected %s to be detected; got %s", name, frameworkNames(check))
}

func requireNoFramework(t *testing.T, check *schema.TinkitCheck, name string) {
	t.Helper()
	for _, f := range check.FrameworksDetected {
		if f.Name == name {
			t.Errorf("%s must not be detected here; got %s", name, frameworkNames(check))
			return
		}
	}
}

func frameworkNames(check *schema.TinkitCheck) []string {
	names := make([]string, 0, len(check.FrameworksDetected))
	for _, f := range check.FrameworksDetected {
		names = append(names, f.Name)
	}
	return names
}

func TestClassifier_HybridDetection(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "auth"), 0755)
	os.MkdirAll(filepath.Join(dir, "controllers"), 0755)
	os.MkdirAll(filepath.Join(dir, "services"), 0755)

	result := ClassifyStructure(dir, repoExcluder(nil))
	if result.Style != schema.StyleHybrid {
		t.Errorf("expected hybrid, got %s", result.Style)
	}
}
