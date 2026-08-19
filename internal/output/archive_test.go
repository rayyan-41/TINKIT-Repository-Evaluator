package output

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

func TestArchiveRun(t *testing.T) {
	dir := t.TempDir()
	latestDir := filepath.Join(dir, ".tinkit", "latest")
	runsDir := filepath.Join(dir, ".tinkit", "runs")

	os.MkdirAll(latestDir, 0755)
	os.WriteFile(filepath.Join(latestDir, "security.json"), []byte(`{"category":"security"}`), 0644)

	archiveDir := filepath.Join(latestDir, "api")
	os.MkdirAll(archiveDir, 0755)
	os.WriteFile(filepath.Join(archiveDir, "_index.json"), []byte(`{}`), 0644)

	manifest := &schema.TinkitManifest{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		Run: schema.RunInfo{
			RunNumber: 1,
			CommitSHA: "a1b2c3d",
			Branch:    "main",
			Mode:      "complete",
		},
		Categories: map[string]schema.CategoryInfo{
			"security": {Status: schema.StatusSucceeded, TotalFindings: 3, Path: ".tinkit/latest/security.json"},
		},
	}

	if err := ArchiveRun(runsDir, "2026-08-17T14-30-00Z", 1, "a1b2c3d", manifest, latestDir); err != nil {
		t.Fatalf("archive: %v", err)
	}

	destDir := filepath.Join(runsDir, "2026-08-17T14-30-00Z_T1_a1b2c3d")
	data, err := os.ReadFile(filepath.Join(destDir, "security.json"))
	if err != nil {
		t.Fatalf("read archived file: %v", err)
	}
	if string(data) != `{"category":"security"}` {
		t.Errorf("archived content mismatch: %s", data)
	}

	apiData, err := os.ReadFile(filepath.Join(destDir, "api", "_index.json"))
	if err != nil {
		t.Fatalf("read archived api index: %v", err)
	}
	if string(apiData) != `{}` {
		t.Errorf("archived api index mismatch: %s", apiData)
	}

	// §11: the run directory mirrors the manifest as well as the shards. This is
	// the file `tinkit diff` reads to resolve any ref.
	manifestData, err := os.ReadFile(filepath.Join(destDir, "tinkit.json"))
	if err != nil {
		t.Fatalf("read archived manifest: %v", err)
	}
	var archived schema.TinkitManifest
	if err := json.Unmarshal(manifestData, &archived); err != nil {
		t.Fatalf("parse archived manifest: %v", err)
	}
	if archived.Run.RunNumber != 1 {
		t.Errorf("archived manifest run number mismatch: %d", archived.Run.RunNumber)
	}
	if archived.Categories["security"].TotalFindings != 3 {
		t.Errorf("archived manifest categories not preserved: %+v", archived.Categories)
	}

	mdData, err := os.ReadFile(filepath.Join(destDir, "tinkit.md"))
	if err != nil {
		t.Fatalf("read archived manifest markdown: %v", err)
	}
	if !strings.Contains(string(mdData), "security") {
		t.Errorf("archived manifest markdown missing category: %s", mdData)
	}
}

func TestArchiveRun_NilManifest(t *testing.T) {
	dir := t.TempDir()
	latestDir := filepath.Join(dir, ".tinkit", "latest")
	runsDir := filepath.Join(dir, ".tinkit", "runs")
	os.MkdirAll(latestDir, 0755)

	if err := ArchiveRun(runsDir, "2026-08-17T14-30-00Z", 1, "a1b2c3d", nil, latestDir); err == nil {
		t.Error("expected error archiving a run with no manifest")
	}
}

func TestParseRunDirName(t *testing.T) {
	ts, n, sha, err := ParseRunDirName("2026-08-17T14-30-00Z_T1_a1b2c3d")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if ts != "2026-08-17T14-30-00Z" {
		t.Errorf("timestamp mismatch: %s", ts)
	}
	if n != 1 {
		t.Errorf("run number mismatch: %d", n)
	}
	if sha != "a1b2c3d" {
		t.Errorf("sha mismatch: %s", sha)
	}
}

func TestParseRunDirName_Invalid(t *testing.T) {
	_, _, _, err := ParseRunDirName("invalid")
	if err == nil {
		t.Error("expected error for invalid dir name")
	}
}

// An archived manifest must address the snapshot beside it. Copied verbatim it
// would point every category at .tinkit/latest/, i.e. at whatever the most
// recent run happens to contain -- describing different content than the
// archive it lives in.
func TestArchiveRun_RebasesCategoryPaths(t *testing.T) {
	dir := t.TempDir()
	latestDir := filepath.Join(dir, ".tinkit", "latest")
	runsDir := filepath.Join(dir, ".tinkit", "runs")
	os.MkdirAll(latestDir, 0755)
	os.WriteFile(filepath.Join(latestDir, "security.json"), []byte(`{"category":"security"}`), 0644)

	manifest := &schema.TinkitManifest{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		Run:                 schema.RunInfo{RunNumber: 3, CommitSHA: "a1b2c3d"},
		Categories: map[string]schema.CategoryInfo{
			"security": {Status: schema.StatusSucceeded, Path: ".tinkit/latest/security.json"},
			"api": {
				Status: schema.StatusSucceeded,
				Index:  ".tinkit/latest/api/_index.json",
				Shards: []string{"auth"},
			},
		},
	}

	if err := ArchiveRun(runsDir, "2026-08-17T14-30-00Z", 3, "a1b2c3d", manifest, latestDir); err != nil {
		t.Fatalf("archive: %v", err)
	}

	destDir := filepath.Join(runsDir, "2026-08-17T14-30-00Z_T3_a1b2c3d")
	data, err := os.ReadFile(filepath.Join(destDir, "tinkit.json"))
	if err != nil {
		t.Fatalf("read archived manifest: %v", err)
	}
	var archived schema.TinkitManifest
	if err := json.Unmarshal(data, &archived); err != nil {
		t.Fatalf("parse archived manifest: %v", err)
	}

	if got := archived.Categories["security"].Path; got != "security.json" {
		t.Errorf("archived path not rebased: %q", got)
	}
	if got := archived.Categories["api"].Index; got != "api/_index.json" {
		t.Errorf("archived index not rebased: %q", got)
	}

	// The caller's manifest -- the one written to the repo root -- must be
	// untouched, since its paths are repo-relative.
	if got := manifest.Categories["security"].Path; got != ".tinkit/latest/security.json" {
		t.Errorf("caller manifest was mutated: %q", got)
	}
}
