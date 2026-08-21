package adapters

import (
	"context"
	"os/exec"
	"strconv"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

type GitAdapter struct{}

func NewGitAdapter() *GitAdapter {
	return &GitAdapter{}
}

func (a *GitAdapter) Name() string {
	return "git"
}

func (a *GitAdapter) Category() string {
	return "git_history"
}

func (a *GitAdapter) IsApplicable(check *schema.TinkitCheck) bool {
	return true
}

func (a *GitAdapter) Run(ctx context.Context, repoPath string, opts RunOptions) (*CategoryResult, error) {
	if _, ok := opts.Lookup("git"); !ok {
		return ToolNotInstalled("git_history", "git", "install git from your package manager"), nil
	}

	// A tree that is not a git working copy is not a failure -- it is a repo
	// with no history to report. `git log` exits 128 for it, and treating that
	// as a stage failure took down the whole scan (section 8 makes a scan
	// all-or-nothing) with the reason "exit status 128". Exported source trees,
	// vendored directories and unpacked archives are all ordinary things to
	// point Tinkit at.
	if !a.isWorkTree(ctx, repoPath) {
		return &CategoryResult{
			Category: "git_history",
			Status:   schema.StatusNotApplicable,
			Reason:   "not a git working tree; no commit history to read",
		}, nil
	}

	commits, err := a.getRecentCommits(ctx, repoPath, 50)
	if err != nil {
		return &CategoryResult{
			Category: "git_history",
			Status:   schema.StatusFailed,
			Reason:   commandFailureReason(err),
		}, nil
	}

	// An initialized repository with no commits yet: it ran, there is nothing
	// to report. Distinct from not_applicable and from failed (section 2.2).
	if len(commits) == 0 {
		return &CategoryResult{
			Category: "git_history",
			Status:   schema.StatusSucceededEmpty,
			Reason:   "no commits yet",
		}, nil
	}

	return &CategoryResult{
		Category: "git_history",
		Status:   schema.StatusSucceeded,
		Commits:  commits,
	}, nil
}

// isWorkTree reports whether repoPath is inside a git working copy.
func (a *GitAdapter) isWorkTree(ctx context.Context, repoPath string) bool {
	cmd := exec.CommandContext(ctx, "git", "-C", repoPath, "rev-parse", "--is-inside-work-tree")
	output, err := cmd.Output()
	return err == nil && strings.TrimSpace(string(output)) == "true"
}

func (a *GitAdapter) getRecentCommits(ctx context.Context, repoPath string, limit int) ([]schema.Commit, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", repoPath, "log",
		"--format=%H|%s|%an|%aI",
		"--no-renames",
		"-n", strconv.Itoa(limit),
	)
	output, err := cmd.Output()
	if err != nil {
		// `git log` on a repository with no commits exits 128 with
		// "does not have any commits yet". The work-tree check has already
		// established this is a real repository, so that is an empty history,
		// not a failure.
		if strings.Contains(commandFailureReason(err), "does not have any commits") {
			return nil, nil
		}
		return nil, err
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	var commits []schema.Commit

	for _, line := range lines {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "|", 4)
		if len(parts) < 4 {
			continue
		}

		filesChanged := a.getFilesChanged(ctx, repoPath, parts[0])

		commits = append(commits, schema.Commit{
			SHA:          parts[0],
			Message:      parts[1],
			Author:       parts[2],
			Date:         parts[3],
			FilesChanged: filesChanged,
		})
	}

	return commits, nil
}

func (a *GitAdapter) getFilesChanged(ctx context.Context, repoPath, sha string) int {
	cmd := exec.CommandContext(ctx, "git", "-C", repoPath, "diff-tree",
		"--no-commit-id", "-r", "--name-only", sha,
	)
	output, err := cmd.Output()
	if err != nil {
		return 0
	}
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	count := 0
	for _, l := range lines {
		if l != "" {
			count++
		}
	}
	return count
}
