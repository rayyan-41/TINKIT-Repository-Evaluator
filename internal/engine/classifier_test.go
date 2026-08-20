package engine

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

func TestClassifyStructure_DomainOrganized(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "auth"), 0755)
	os.MkdirAll(filepath.Join(dir, "payments"), 0755)
	os.MkdirAll(filepath.Join(dir, "users"), 0755)

	result := ClassifyStructure(dir, repoExcluder(nil))
	if result.Style != schema.StyleDomainOrganized {
		t.Errorf("expected domain_organized, got %s", result.Style)
	}
	if result.Confidence != schema.ConfidenceHigh {
		t.Errorf("expected high confidence, got %s", result.Confidence)
	}
}

func TestClassifyStructure_LayerOrganized(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "controllers"), 0755)
	os.MkdirAll(filepath.Join(dir, "services"), 0755)
	os.MkdirAll(filepath.Join(dir, "models"), 0755)
	os.MkdirAll(filepath.Join(dir, "views"), 0755)

	result := ClassifyStructure(dir, repoExcluder(nil))
	if result.Style != schema.StyleLayerOrganized {
		t.Errorf("expected layer_organized, got %s", result.Style)
	}
	if result.Confidence != schema.ConfidenceHigh {
		t.Errorf("expected high confidence, got %s", result.Confidence)
	}
}

func TestClassifyStructure_Hybrid(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "auth"), 0755)
	os.MkdirAll(filepath.Join(dir, "controllers"), 0755)
	os.MkdirAll(filepath.Join(dir, "services"), 0755)

	result := ClassifyStructure(dir, repoExcluder(nil))
	if result.Style != schema.StyleHybrid {
		t.Errorf("expected hybrid, got %s", result.Style)
	}
}

func TestClassifyStructure_Flat(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "src"), 0755)
	os.MkdirAll(filepath.Join(dir, "lib"), 0755)

	result := ClassifyStructure(dir, repoExcluder(nil))
	if result.Style != schema.StyleFlat {
		t.Errorf("expected flat, got %s", result.Style)
	}
}

func TestClassifyStructure_EmptyRepo(t *testing.T) {
	dir := t.TempDir()
	result := ClassifyStructure(dir, repoExcluder(nil))
	if result.Style != schema.StyleFlat {
		t.Errorf("expected flat for empty repo, got %s", result.Style)
	}
}

func TestClusterByFilenameStem(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "controllers"), 0755)
	os.MkdirAll(filepath.Join(dir, "services"), 0755)
	os.WriteFile(filepath.Join(dir, "controllers", "auth_controller.py"), []byte(""), 0644)
	os.WriteFile(filepath.Join(dir, "services", "auth_service.py"), []byte(""), 0644)

	clusters := ClusterByFilenameStem(dir, repoExcluder(nil))
	found := false
	for _, c := range clusters {
		if c.Stem == "auth" {
			found = true
			if len(c.Files) != 2 {
				t.Errorf("expected 2 files in auth cluster, got %d", len(c.Files))
			}
		}
	}
	if !found {
		t.Error("expected 'auth' cluster not found")
	}
}

func TestDefaultGroupingStrategy(t *testing.T) {
	strategies := defaultGroupingStrategy(schema.StyleDomainOrganized)
	if strategies["api"] != schema.GroupByDirectoryPrefix {
		t.Errorf("expected directory_prefix for domain_organized api, got %s", strategies["api"])
	}

	strategies = defaultGroupingStrategy(schema.StyleLayerOrganized)
	if strategies["api"] != schema.GroupByFilenameStem {
		t.Errorf("expected filename_stem_cluster for layer_organized api, got %s", strategies["api"])
	}

	strategies = defaultGroupingStrategy(schema.StyleFlat)
	if strategies["api"] != schema.GroupBySizePagination {
		t.Errorf("expected size_pagination for flat api, got %s", strategies["api"])
	}
}
