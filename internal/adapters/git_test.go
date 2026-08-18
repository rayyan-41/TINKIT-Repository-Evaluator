package adapters

import (
	"context"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

func TestGitAdapter_Name(t *testing.T) {
	a := NewGitAdapter()
	if a.Name() != "git" {
		t.Errorf("expected 'git', got %q", a.Name())
	}
	if a.Category() != "git_history" {
		t.Errorf("expected 'git_history', got %q", a.Category())
	}
}

func TestGitAdapter_IsApplicable(t *testing.T) {
	a := NewGitAdapter()
	if !a.IsApplicable(nil) {
		t.Error("git adapter should always be applicable")
	}
}

func TestGitAdapter_Run(t *testing.T) {
	a := NewGitAdapter()
	ctx := context.Background()

	result, err := a.Run(ctx, "../../", RunOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Status != schema.StatusSucceeded {
		t.Errorf("expected succeeded, got %s", result.Status)
	}
	if result.Category != "git_history" {
		t.Errorf("expected git_history, got %s", result.Category)
	}
}
