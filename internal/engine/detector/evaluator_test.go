package detector

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/engine/detector/rules"
)

func TestEvaluateFileContentPattern(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "app.py"), []byte("from fastapi import FastAPI\n"), 0644)

	e := NewSignalEvaluator(dir)
	matched, signal, err := e.evaluateFileContent("from fastapi import", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !matched {
		t.Error("expected match")
	}
	if signal == "" {
		t.Error("expected signal description")
	}
}

func TestEvaluateFileContentPattern_NoMatch(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "app.py"), []byte("print('hello')\n"), 0644)

	e := NewSignalEvaluator(dir)
	matched, _, err := e.evaluateFileContent("from fastapi import", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if matched {
		t.Error("expected no match")
	}
}

func TestEvaluateFileExists(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM python:3.11\n"), 0644)

	e := NewSignalEvaluator(dir)
	matched, _, err := e.evaluateFileExists("Dockerfile")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !matched {
		t.Error("expected match")
	}
}

func TestEvaluateManifestExists(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "requirements.txt"), []byte("fastapi\n"), 0644)

	e := NewSignalEvaluator(dir)
	matched, _, err := e.evaluateManifestExists("requirements.txt")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !matched {
		t.Error("expected match")
	}
}

func TestEvaluateManifestExists_NotFound(t *testing.T) {
	dir := t.TempDir()
	e := NewSignalEvaluator(dir)
	matched, _, err := e.evaluateManifestExists("package.json")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if matched {
		t.Error("expected no match")
	}
}

func TestEvaluateFileExtension(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "main.py"), []byte("print('hi')\n"), 0644)

	e := NewSignalEvaluator(dir)
	matched, _, err := e.evaluateFileExtension(".py")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !matched {
		t.Error("expected match")
	}
}

func TestEvaluateDirectoryName(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "controllers"), 0755)

	e := NewSignalEvaluator(dir)
	matched, _, err := e.evaluateDirectoryName("controllers")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !matched {
		t.Error("expected match")
	}
}

func TestManifestExistsFindsSubdirectoryManifests(t *testing.T) {
	// evaluateManifestExists used to stat repoPath/pattern and nothing else, so
	// a manifest one directory down was invisible. A repo laid out as
	// app/package.json reported "no manifest files found" and skipped the whole
	// dependencies stage -- which is every monorepo, every frontend beside a
	// backend, every python package under src/.
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "app"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "app", "package.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	e := NewSignalEvaluator(dir)
	found, signal, err := e.EvaluateSignal(rules.Signal{Type: "manifest_exists", Pattern: "package.json"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !found {
		t.Fatal("expected app/package.json to be found")
	}
	// The signal says where it actually is, not just that something matched.
	if !strings.Contains(signal, "app/package.json") {
		t.Errorf("expected the signal to name the location, got %q", signal)
	}
}

func TestManifestExistsIgnoresExcludedTrees(t *testing.T) {
	// A manifest inside node_modules describes a dependency, not this repo.
	dir := t.TempDir()
	nested := filepath.Join(dir, "node_modules", "left-pad")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "package.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	e := NewSignalEvaluator(dir)
	found, _, err := e.EvaluateSignal(rules.Signal{Type: "manifest_exists", Pattern: "package.json"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if found {
		t.Error("a manifest inside node_modules must not count as the repo's own")
	}
}
