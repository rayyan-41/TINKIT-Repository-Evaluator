package detector

import (
	"os"
	"path/filepath"
	"testing"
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
