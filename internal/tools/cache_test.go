package tools

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/config"
)

func TestGetBinDir(t *testing.T) {
	dir := GetBinDir("/repo")
	expected := filepath.Join("/repo", ".tinkit", "bin")
	if dir != expected {
		t.Errorf("expected %q, got %q", expected, dir)
	}
}

func TestEnsureBinDir(t *testing.T) {
	dir := t.TempDir()
	if err := EnsureBinDir(dir); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	binDir := GetBinDir(dir)
	info, err := os.Stat(binDir)
	if err != nil {
		t.Fatalf("expected bin dir to exist: %v", err)
	}
	if !info.IsDir() {
		t.Error("expected bin dir to be a directory")
	}
}

func TestIsToolCached_False(t *testing.T) {
	dir := t.TempDir()
	platform := Platform{OS: "linux", Arch: "amd64"}

	if IsToolCached(dir, "ripgrep", platform) {
		t.Error("expected tool not cached")
	}
}

func TestIsToolCached_True(t *testing.T) {
	dir := t.TempDir()
	platform := Platform{OS: "linux", Arch: "amd64"}

	binDir := GetBinDir(dir)
	os.MkdirAll(binDir, 0755)
	os.WriteFile(filepath.Join(binDir, "rg"), []byte("fake"), 0755)

	if !IsToolCached(dir, "ripgrep", platform) {
		t.Error("expected tool to be cached")
	}
}

func TestVerifyCache_NoLock(t *testing.T) {
	dir := t.TempDir()
	platform := Platform{OS: "linux", Arch: "amd64"}

	if err := VerifyCache(dir, nil, platform); err != nil {
		t.Errorf("expected no error with nil lock, got: %v", err)
	}
}

func TestVerifyCache_MissingTool(t *testing.T) {
	dir := t.TempDir()
	platform := Platform{OS: "linux", Arch: "amd64"}

	lock := &config.TinkitLock{
		Tools: map[string]config.ToolEntry{
			"ripgrep": {BinaryVersion: "14.1.1"},
		},
	}

	err := VerifyCache(dir, lock, platform)
	if err == nil {
		t.Error("expected error for missing tool")
	}
}

// A file that reports no parseable version is not treated as a mismatch:
// refusing to scan because a tool has an unusual --version banner would be
// worse than proceeding. The mismatch path is covered by
// TestVerifyCache_DetectsSwappedBinary, which uses a binary that does report one.
func TestVerifyCache_UnparseableVersionIsNotAMismatch(t *testing.T) {
	dir := t.TempDir()
	platform := DetectPlatform()

	binDir := GetBinDir(dir)
	os.MkdirAll(binDir, 0755)
	os.WriteFile(filepath.Join(binDir, "rg"+platform.BinaryExt()), []byte("fake"), 0755)

	lock := &config.TinkitLock{
		Tools: map[string]config.ToolEntry{
			"ripgrep": {BinaryVersion: "13.0.0"},
		},
	}

	if err := VerifyCache(dir, lock, platform); err != nil {
		t.Errorf("expected no hard failure for an unparseable version, got: %v", err)
	}
}

// §9: an installed tool that does not match tinkit.lock must hard-fail.
//
// The old check compared the lockfile against the catalog constant compiled
// into Tinkit, so it could only ever notice "this lockfile predates this
// build" -- a binary swapped by hand, which is exactly the case §9 describes,
// went undetected. This builds a real executable that reports a known version.
func TestVerifyCache_DetectsSwappedBinary(t *testing.T) {
	platform := DetectPlatform()
	dir := t.TempDir()
	binDir := GetBinDir(dir)
	if err := os.MkdirAll(binDir, 0755); err != nil {
		t.Fatal(err)
	}

	stub := filepath.Join(binDir, "rg"+platform.BinaryExt())
	writeVersionStub(t, stub, "ripgrep 9.9.9")

	lock := &config.TinkitLock{
		Tools: map[string]config.ToolEntry{
			"ripgrep": {BinaryVersion: "15.2.0"},
		},
	}

	err := VerifyCache(dir, lock, platform)
	if err == nil {
		t.Fatal("expected a mismatch for an installed 9.9.9 against a pinned 15.2.0")
	}
	if !strings.Contains(err.Error(), "9.9.9") || !strings.Contains(err.Error(), "15.2.0") {
		t.Errorf("error should name both versions, got: %v", err)
	}
}

func TestVerifyCache_MatchingBinaryPasses(t *testing.T) {
	platform := DetectPlatform()
	dir := t.TempDir()
	binDir := GetBinDir(dir)
	if err := os.MkdirAll(binDir, 0755); err != nil {
		t.Fatal(err)
	}

	stub := filepath.Join(binDir, "rg"+platform.BinaryExt())
	writeVersionStub(t, stub, "ripgrep 15.2.0")

	lock := &config.TinkitLock{
		Tools: map[string]config.ToolEntry{
			"ripgrep": {BinaryVersion: "15.2.0"},
		},
	}

	if err := VerifyCache(dir, lock, platform); err != nil {
		t.Errorf("expected a matching version to pass, got: %v", err)
	}
}

// Externally installed tools live outside .tinkit/bin, so their absence there
// is not a lockfile violation.
func TestVerifyCache_SkipsExternallyInstalledTools(t *testing.T) {
	dir := t.TempDir()
	lock := &config.TinkitLock{
		Tools: map[string]config.ToolEntry{
			"semgrep": {BinaryVersion: "1.173.0"},
		},
	}

	if err := VerifyCache(dir, lock, DetectPlatform()); err != nil {
		t.Errorf("expected externally installed tools to be skipped, got: %v", err)
	}
}

// writeVersionStub creates a tiny executable that prints a version banner.
func writeVersionStub(t *testing.T, path, banner string) {
	t.Helper()

	if runtime.GOOS == "windows" {
		// A .exe cannot be faked with a script, so build one.
		src := filepath.Join(t.TempDir(), "main.go")
		prog := "package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Println(\"" + banner + "\") }\n"
		if err := os.WriteFile(src, []byte(prog), 0644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("go", "build", "-o", path, src)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Skipf("could not build version stub: %v: %s", err, out)
		}
		return
	}

	script := "#!/bin/sh\necho '" + banner + "'\n"
	if err := os.WriteFile(path, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
}

// The version cache must not let a swapped binary through. Probing is cached
// against the file's size and mtime precisely so that a changed file is
// re-probed; if that key were wrong, section 9's guarantee would hold only
// until the first successful scan.
func TestVerifyCache_CacheDoesNotHideASwap(t *testing.T) {
	platform := DetectPlatform()
	dir := t.TempDir()
	binDir := GetBinDir(dir)
	if err := os.MkdirAll(binDir, 0755); err != nil {
		t.Fatal(err)
	}

	stub := filepath.Join(binDir, "rg"+platform.BinaryExt())
	writeVersionStub(t, stub, "ripgrep 15.2.0")

	lock := &config.TinkitLock{
		Tools: map[string]config.ToolEntry{"ripgrep": {BinaryVersion: "15.2.0"}},
	}

	// First pass populates the cache.
	if err := VerifyCache(dir, lock, platform); err != nil {
		t.Fatalf("expected the matching binary to pass: %v", err)
	}
	if _, err := os.Stat(filepath.Join(binDir, versionCacheFile)); err != nil {
		t.Fatalf("expected the version cache to be written: %v", err)
	}

	// Second pass is served from the cache and must still pass.
	if err := VerifyCache(dir, lock, platform); err != nil {
		t.Fatalf("expected the cached result to pass: %v", err)
	}

	// Now swap the binary for one reporting a different version.
	writeVersionStub(t, stub, "ripgrep 9.9.9")
	err := VerifyCache(dir, lock, platform)
	if err == nil {
		t.Fatal("expected the swap to be detected despite the cache")
	}
	if !strings.Contains(err.Error(), "9.9.9") {
		t.Errorf("error should report the installed version, got: %v", err)
	}
}
