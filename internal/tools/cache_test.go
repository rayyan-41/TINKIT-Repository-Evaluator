package tools

import (
	"os"
	"path/filepath"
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

func TestVerifyCache_VersionMismatch(t *testing.T) {
	dir := t.TempDir()
	platform := Platform{OS: "linux", Arch: "amd64"}

	binDir := GetBinDir(dir)
	os.MkdirAll(binDir, 0755)
	os.WriteFile(filepath.Join(binDir, "rg"), []byte("fake"), 0755)

	lock := &config.TinkitLock{
		Tools: map[string]config.ToolEntry{
			"ripgrep": {BinaryVersion: "13.0.0"},
		},
	}

	err := VerifyCache(dir, lock, platform)
	if err == nil {
		t.Error("expected error for version mismatch")
	}
}
