package engine

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/config"
	"github.com/rayyan-41/Tinkit/internal/schema"
)

func TestCheck_PythonFastAPI(t *testing.T) {
	fixturePath := filepath.Join("..", "..", "fixtures", "fixture-python-fastapi")
	if _, err := os.Stat(fixturePath); os.IsNotExist(err) {
		t.Skip("fixture not found")
	}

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
	fixturePath := filepath.Join("..", "..", "fixtures", "fixture-node-express")
	if _, err := os.Stat(fixturePath); os.IsNotExist(err) {
		t.Skip("fixture not found")
	}

	cfg := config.DefaultConfig()
	check, err := RunCheck(fixturePath, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if check.Stats.TotalFiles == 0 {
		t.Error("expected files detected")
	}

	if check.Applicability["secrets"].Status != schema.StatusSucceeded {
		t.Error("expected secrets applicable")
	}
}

func TestCheck_GoPlain(t *testing.T) {
	fixturePath := filepath.Join("..", "..", "fixtures", "fixture-go-plain")
	if _, err := os.Stat(fixturePath); os.IsNotExist(err) {
		t.Skip("fixture not found")
	}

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
	fixturePath := filepath.Join("..", "..", "fixtures", "fixture-terraform-only")
	if _, err := os.Stat(fixturePath); os.IsNotExist(err) {
		t.Skip("fixture not found")
	}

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
	fixturePath := filepath.Join("..", "..", "fixtures", "fixture-legacy-layered")
	if _, err := os.Stat(fixturePath); os.IsNotExist(err) {
		t.Skip("fixture not found")
	}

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
	fixturePath := filepath.Join("..", "..", "fixtures", "fixture-stray-manage")
	if _, err := os.Stat(fixturePath); os.IsNotExist(err) {
		t.Skip("fixture not found")
	}

	cfg := config.DefaultConfig()
	check, err := RunCheck(fixturePath, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if check.Applicability["api"].Status != schema.StatusSucceeded {
		t.Error("expected api applicable (FastAPI detected)")
	}

	if check.Applicability["security"].Status != schema.StatusSucceeded {
		t.Error("expected security applicable")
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
	fixturePath := filepath.Join("..", "..", "fixtures", "fixture-python-fastapi")
	if _, err := os.Stat(fixturePath); os.IsNotExist(err) {
		t.Skip("fixture not found")
	}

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

func TestClassifier_HybridDetection(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "auth"), 0755)
	os.MkdirAll(filepath.Join(dir, "controllers"), 0755)
	os.MkdirAll(filepath.Join(dir, "services"), 0755)

	result := ClassifyStructure(dir)
	if result.Style != schema.StyleHybrid {
		t.Errorf("expected hybrid, got %s", result.Style)
	}
}
