package output

import (
	"path/filepath"
	"testing"
)

func TestRunState_LoadSave(t *testing.T) {
	dir := t.TempDir()
	tinkitDir := filepath.Join(dir, ".tinkit")

	state, err := LoadRunState(tinkitDir)
	if err != nil {
		t.Fatalf("load empty state: %v", err)
	}
	if state.RunNumber != 0 {
		t.Errorf("expected 0, got %d", state.RunNumber)
	}

	state.RunNumber = 5
	if err := SaveRunState(tinkitDir, state); err != nil {
		t.Fatalf("save: %v", err)
	}

	loaded, err := LoadRunState(tinkitDir)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if loaded.RunNumber != 5 {
		t.Errorf("expected 5, got %d", loaded.RunNumber)
	}
}

func TestNextRunNumber(t *testing.T) {
	dir := t.TempDir()
	tinkitDir := filepath.Join(dir, ".tinkit")

	n1, err := NextRunNumber(tinkitDir)
	if err != nil {
		t.Fatalf("next 1: %v", err)
	}
	if n1 != 1 {
		t.Errorf("expected 1, got %d", n1)
	}

	n2, err := NextRunNumber(tinkitDir)
	if err != nil {
		t.Fatalf("next 2: %v", err)
	}
	if n2 != 2 {
		t.Errorf("expected 2, got %d", n2)
	}
}
