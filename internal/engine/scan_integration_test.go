package engine

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/config"
	"github.com/rayyan-41/Tinkit/internal/schema"
)

// These exercise scan and diff end to end against a real git repository.
//
// Phase 8 asked for exactly this and it did not exist: every integration test
// covered `check` only, and the determinism smoke test looked at check output
// alone. That is why a manifest pointing at a nonexistent api.json, an archive
// with no manifest in it, and an off-by-one run counter all survived a green
// suite.
//
// Only the API and git-history adapters run here, since they are the two that
// need no external tool. Adapter-level coverage of the rest is in
// internal/adapters.

func newScanRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()

	for name, body := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}

	git(t, dir, "init")
	git(t, dir, "add", "-A")
	commit(t, dir, "initial commit")
	return dir
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func commit(t *testing.T, dir, message string) {
	t.Helper()
	cmd := exec.Command("git", "-C", dir,
		"-c", "user.email=test@example.com", "-c", "user.name=test",
		"commit", "-m", message)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git commit: %v\n%s", err, out)
	}
}

// scanRepo runs check then scan, restricting the run to adapters that need no
// external tool so the test is hermetic.
func scanRepo(t *testing.T, dir string) *ScanResult {
	t.Helper()

	cfg := config.DefaultConfig()
	check, err := RunCheck(dir, cfg)
	if err != nil {
		t.Fatalf("check: %v", err)
	}

	for name, entry := range check.Applicability {
		if name == "api" {
			continue
		}
		entry.Status = schema.StatusNotApplicable
		check.Applicability[name] = entry
	}

	result, err := RunScan(dir, check, nil, cfg)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	return result
}

const fastAPIMain = `from fastapi import FastAPI

app = FastAPI()

@app.post("/auth/login")
async def login(): return {}

@app.get("/auth/me")
async def me(): return {}

@app.get("/payments/history")
async def history(): return {}
`

// Every pointer the manifest advertises must resolve. The api entry used to
// name .tinkit/latest/api.json, a file nothing ever wrote.
func TestScan_ManifestPointersResolve(t *testing.T) {
	dir := newScanRepo(t, map[string]string{
		"main.py":          fastAPIMain,
		"requirements.txt": "fastapi==0.104.1\n",
	})

	result := scanRepo(t, dir)
	manifest := result.Manifest

	api, ok := manifest.Categories["api"]
	if !ok {
		t.Fatal("api category missing from manifest")
	}

	if api.Path != "" {
		t.Errorf("api should be described by an index, not a single file; got path %q", api.Path)
	}
	if api.Index == "" {
		t.Fatal("api index pointer is empty")
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(api.Index))); err != nil {
		t.Errorf("manifest index pointer does not resolve: %s (%v)", api.Index, err)
	}
	if len(api.Shards) == 0 {
		t.Error("api shard list is empty")
	}
	if api.GroupedBy == "" || api.GroupingConfidence == "" {
		t.Errorf("grouping metadata missing: grouped_by=%q confidence=%q", api.GroupedBy, api.GroupingConfidence)
	}

	// Each named shard must exist, and the index must agree with the manifest.
	indexData, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(api.Index)))
	if err != nil {
		t.Fatalf("reading api index: %v", err)
	}
	var index schema.APIIndex
	if err := json.Unmarshal(indexData, &index); err != nil {
		t.Fatalf("parsing api index: %v", err)
	}
	if len(index.Shards) != len(api.Shards) {
		t.Errorf("index lists %d shards, manifest lists %d", len(index.Shards), len(api.Shards))
	}
	for _, ref := range index.Shards {
		p := filepath.Join(dir, ".tinkit", "latest", "api", filepath.FromSlash(ref.Path))
		if _, err := os.Stat(p); err != nil {
			t.Errorf("shard %s does not resolve: %v", ref.Path, err)
		}
	}

	// Every category with a path pointer must resolve too.
	for name, info := range manifest.Categories {
		if info.Path == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(info.Path))); err != nil {
			t.Errorf("category %s path does not resolve: %s (%v)", name, info.Path, err)
		}
	}
}

// §11: an archived run mirrors the manifest as well as the shard tree, and the
// directory name's run number must match the manifest inside it.
func TestScan_ArchiveIsSelfContained(t *testing.T) {
	dir := newScanRepo(t, map[string]string{
		"main.py":          fastAPIMain,
		"requirements.txt": "fastapi==0.104.1\n",
	})

	scanRepo(t, dir)

	runsDir := filepath.Join(dir, ".tinkit", "runs")
	entries, err := os.ReadDir(runsDir)
	if err != nil {
		t.Fatalf("reading runs dir: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 archived run, got %d", len(entries))
	}

	runDir := filepath.Join(runsDir, entries[0].Name())

	data, err := os.ReadFile(filepath.Join(runDir, "tinkit.json"))
	if err != nil {
		t.Fatalf("archived run has no manifest: %v", err)
	}
	var archived schema.TinkitManifest
	if err := json.Unmarshal(data, &archived); err != nil {
		t.Fatalf("parsing archived manifest: %v", err)
	}

	_, runNumber, _, err := parseRunDirName(entries[0].Name())
	if err != nil {
		t.Fatalf("parsing run dir name: %v", err)
	}
	if archived.Run.RunNumber != runNumber {
		t.Errorf("directory says T%d, manifest says %d", runNumber, archived.Run.RunNumber)
	}

	// Archived pointers must address the snapshot, not .tinkit/latest.
	for name, info := range archived.Categories {
		if info.Path != "" {
			if strings.HasPrefix(info.Path, ".tinkit/") {
				t.Errorf("category %s still points into .tinkit/latest: %s", name, info.Path)
			}
			if _, err := os.Stat(filepath.Join(runDir, filepath.FromSlash(info.Path))); err != nil {
				t.Errorf("archived %s path does not resolve: %s (%v)", name, info.Path, err)
			}
		}
		if info.Index != "" {
			if _, err := os.Stat(filepath.Join(runDir, filepath.FromSlash(info.Index))); err != nil {
				t.Errorf("archived %s index does not resolve: %s (%v)", name, info.Index, err)
			}
		}
	}
}

// §14's determinism requirement applied to scan output, not just check.
func TestScan_OutputIsDeterministic(t *testing.T) {
	dir := newScanRepo(t, map[string]string{
		"main.py":          fastAPIMain,
		"requirements.txt": "fastapi==0.104.1\n",
	})

	read := func() map[string]string {
		files := map[string]string{}
		latest := filepath.Join(dir, ".tinkit", "latest")
		err := filepath.Walk(latest, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return err
			}
			rel, _ := filepath.Rel(latest, path)
			data, readErr := os.ReadFile(path)
			if readErr != nil {
				return readErr
			}
			files[filepath.ToSlash(rel)] = string(data)
			return nil
		})
		if err != nil {
			t.Fatalf("walking latest: %v", err)
		}
		return files
	}

	scanRepo(t, dir)
	first := read()

	scanRepo(t, dir)
	second := read()

	if len(first) != len(second) {
		t.Fatalf("run 1 produced %d files, run 2 produced %d", len(first), len(second))
	}
	for name, body := range first {
		other, ok := second[name]
		if !ok {
			t.Errorf("%s present in run 1 but not run 2", name)
			continue
		}
		if body != other {
			t.Errorf("%s differs between runs:\n--- run 1 ---\n%s\n--- run 2 ---\n%s", name, body, other)
		}
	}
}

// diff must resolve a real archived run and report a genuine change. Every ref
// form previously failed, because run directories carried no manifest.
func TestDiff_AgainstRealScanRuns(t *testing.T) {
	dir := newScanRepo(t, map[string]string{
		"main.py":          fastAPIMain,
		"requirements.txt": "fastapi==0.104.1\n",
	})

	scanRepo(t, dir)

	// Add an endpoint and rescan.
	updated := fastAPIMain + `
@app.post("/payments/refund")
async def refund(): return {}
`
	if err := os.WriteFile(filepath.Join(dir, "main.py"), []byte(updated), 0644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "-A")
	commit(t, dir, "add refund endpoint")

	scanRepo(t, dir)

	runsDir := filepath.Join(dir, ".tinkit", "runs")

	fromRef, toRef, err := GetLatestRuns(runsDir)
	if err != nil {
		t.Fatalf("resolving latest runs: %v", err)
	}

	fromManifest, err := LoadManifestFromRunDir(runsDir, fromRef)
	if err != nil {
		t.Fatalf("loading from manifest: %v", err)
	}
	toManifest, err := LoadManifestFromRunDir(runsDir, toRef)
	if err != nil {
		t.Fatalf("loading to manifest: %v", err)
	}

	diff, err := RunDiff(fromManifest, toManifest,
		filepath.Join(runsDir, fromRef), filepath.Join(runsDir, toRef))
	if err != nil {
		t.Fatalf("diff: %v", err)
	}

	if diff.Summary.New == 0 {
		t.Errorf("expected the added endpoint to show as new; summary was %+v", diff.Summary)
	}

	// T-refs must resolve, and must resolve to the run their directory names
	// claim -- the counter used to be read twice and was off by one.
	for _, ref := range []string{"T1", "T2"} {
		name, manifest, err := ResolveRef(runsDir, ref)
		if err != nil {
			t.Errorf("resolving %s: %v", ref, err)
			continue
		}
		_, runNumber, _, err := parseRunDirName(name)
		if err != nil {
			t.Errorf("parsing %s: %v", name, err)
			continue
		}
		if manifest.Run.RunNumber != runNumber {
			t.Errorf("%s resolved to dir T%d but manifest says %d", ref, runNumber, manifest.Run.RunNumber)
		}
	}
}
