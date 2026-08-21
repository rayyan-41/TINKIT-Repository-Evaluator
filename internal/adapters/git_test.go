package adapters

import (
	"context"
	"os/exec"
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

func TestGitAdapter_NotAWorkTree(t *testing.T) {
	// Section 8 makes a scan all-or-nothing, so reporting a non-repository as a
	// stage failure took down every other category with it -- with the reason
	// "exit status 128".
	a := NewGitAdapter()
	result, err := a.Run(context.Background(), t.TempDir(), RunOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Status != schema.StatusNotApplicable {
		t.Errorf("expected not_applicable, got %s (%s)", result.Status, result.Reason)
	}
	if result.Reason == "" {
		t.Error("expected a reason explaining why the category did not run")
	}
}

func TestGitAdapter_NoCommitsYet(t *testing.T) {
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init").CombinedOutput(); err != nil {
		t.Skipf("git init unavailable: %v (%s)", err, out)
	}

	a := NewGitAdapter()
	result, err := a.Run(context.Background(), dir, RunOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// It ran and found nothing, which is not the same as having nothing to run
	// against (section 2.2).
	if result.Status != schema.StatusSucceededEmpty {
		t.Errorf("expected succeeded_empty, got %s (%s)", result.Status, result.Reason)
	}
}
