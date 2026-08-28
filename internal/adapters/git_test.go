package adapters

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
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
	// omitempty (schema.GitHistoryShard.FileChurn) means an empty-history repo
	// must not carry the key at all, not an empty array -- a consumer that
	// treats key-presence as "this run computed churn" would otherwise be
	// misled by a repo that simply has no commits yet.
	if len(result.FileChurn) != 0 {
		t.Errorf("expected no file churn for a commit-less repo, got %v", result.FileChurn)
	}
	shard := schema.GitHistoryShard{
		TinkitSchemaVersion: "1.0.0",
		Category:            "git_history",
		Status:              result.Status,
		Reason:              result.Reason,
		RecentCommits:       result.Commits,
		FileChurn:           result.FileChurn,
	}
	data, err := json.Marshal(shard)
	if err != nil {
		t.Fatalf("marshal shard: %v", err)
	}
	if strings.Contains(string(data), "file_churn") {
		t.Errorf("expected no file_churn key for a commit-less repo, got %s", data)
	}
}

// setupGitRepoWithCommits creates a temp git repo and, for each entry in
// commitFiles, writes and commits the named files (with content unique to
// that commit, so git actually records each as a change). It returns the
// repo path, or calls t.Skip if git is unavailable -- matching the guard the
// rest of this file already uses so the suite still runs on a machine
// without git on PATH.
func setupGitRepoWithCommits(t *testing.T, commitFiles [][]string) string {
	t.Helper()
	dir := t.TempDir()

	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Skipf("git %v unavailable: %v (%s)", args, err, out)
		}
	}

	run("init")
	run("config", "user.email", "tinkit-test@example.com")
	run("config", "user.name", "Tinkit Test")

	for i, files := range commitFiles {
		for _, f := range files {
			full := filepath.Join(dir, filepath.FromSlash(f))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatalf("mkdir for %s: %v", f, err)
			}
			// Content includes the commit index so the same path written in
			// two different commits is actually a change git will record --
			// diff-tree reports nothing for a file rewritten with identical
			// bytes.
			if err := os.WriteFile(full, []byte(fmt.Sprintf("commit %d\n", i)), 0o644); err != nil {
				t.Fatalf("write %s: %v", f, err)
			}
		}
		run("add", ".")
		run("commit", "-m", fmt.Sprintf("commit %d", i))
	}

	return dir
}

func TestGitAdapter_FileChurnRanking(t *testing.T) {
	// The first commit is a git diff-tree quirk, not a churn contribution: a
	// root commit (no parent) reports no changed files from plain
	// `diff-tree --name-only` unless --root is passed, and getFilesChanged
	// deliberately keeps the existing invocation (task scope: no new git
	// calls). Its files exist only so later commits have something to change.
	dir := setupGitRepoWithCommits(t, [][]string{
		{"root.txt"},
		{"a.txt"},
		{"a.txt", "b.txt"},
		{"a.txt"},
		{"c.txt", "b.txt"},
	})

	a := NewGitAdapter()
	result, err := a.Run(context.Background(), dir, RunOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Status != schema.StatusSucceeded {
		t.Fatalf("expected succeeded, got %s (%s)", result.Status, result.Reason)
	}

	want := []schema.FileChurnEntry{
		{Path: "a.txt", Commits: 3},
		{Path: "b.txt", Commits: 2},
		{Path: "c.txt", Commits: 1},
	}
	if !reflect.DeepEqual(result.FileChurn, want) {
		t.Errorf("ranking order:\ngot  %+v\nwant %+v", result.FileChurn, want)
	}
}

func TestGitAdapter_FileChurnTiesBreakOnPath(t *testing.T) {
	// section 2.1: two files touched the same number of times must not order
	// by map iteration (randomized per run) or the shard is nondeterministic
	// across otherwise-identical runs.
	dir := setupGitRepoWithCommits(t, [][]string{
		{"root.txt"},
		{"z.txt", "a.txt", "m.txt"},
	})

	a := NewGitAdapter()
	result, err := a.Run(context.Background(), dir, RunOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Status != schema.StatusSucceeded {
		t.Fatalf("expected succeeded, got %s (%s)", result.Status, result.Reason)
	}

	want := []schema.FileChurnEntry{
		{Path: "a.txt", Commits: 1},
		{Path: "m.txt", Commits: 1},
		{Path: "z.txt", Commits: 1},
	}
	if !reflect.DeepEqual(result.FileChurn, want) {
		t.Errorf("tie order:\ngot  %+v\nwant %+v", result.FileChurn, want)
	}
}

func TestGitAdapter_FileChurnUsesForwardSlashPaths(t *testing.T) {
	// AGENTS.md invariant 4: a path a tool reports is data, not a host path,
	// and must go through pathfilter.Slash rather than filepath.ToSlash so it
	// reads the same on every platform that parses this shard.
	dir := setupGitRepoWithCommits(t, [][]string{
		{"root.txt"},
		{"sub/dir/file.txt"},
		{"sub/dir/file.txt"},
	})

	a := NewGitAdapter()
	result, err := a.Run(context.Background(), dir, RunOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Status != schema.StatusSucceeded {
		t.Fatalf("expected succeeded, got %s (%s)", result.Status, result.Reason)
	}

	want := []schema.FileChurnEntry{
		{Path: "sub/dir/file.txt", Commits: 2},
	}
	if !reflect.DeepEqual(result.FileChurn, want) {
		t.Errorf("got %+v, want %+v", result.FileChurn, want)
	}
	for _, e := range result.FileChurn {
		if strings.Contains(e.Path, `\`) {
			t.Errorf("path %q contains a backslash; want forward slashes only", e.Path)
		}
	}
}
