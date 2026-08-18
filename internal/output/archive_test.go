package output

import (
	"os"
	"path/filepath"
	"testing"
)

func TestArchiveRun(t *testing.T) {
	dir := t.TempDir()
	latestDir := filepath.Join(dir, ".tinkit", "latest")
	runsDir := filepath.Join(dir, ".tinkit", "runs")

	os.MkdirAll(latestDir, 0755)
	os.WriteFile(filepath.Join(latestDir, "security.json"), []byte(`{"category":"security"}`), 0644)
	os.WriteFile(filepath.Join(latestDir, "manifest.json"), []byte(`{"run_number":1}`), 0644)

	archiveDir := filepath.Join(latestDir, "api")
	os.MkdirAll(archiveDir, 0755)
	os.WriteFile(filepath.Join(archiveDir, "_index.json"), []byte(`{}`), 0644)

	if err := ArchiveRun(runsDir, "2026-08-17T14-30-00Z", 1, "a1b2c3d", latestDir); err != nil {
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
