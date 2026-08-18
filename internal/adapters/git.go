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
	commits, err := a.getRecentCommits(ctx, repoPath, 50)
	if err != nil {
		return &CategoryResult{
			Category: "git_history",
			Status:   schema.StatusFailed,
			Reason:   err.Error(),
		}, nil
	}

	return &CategoryResult{
		Category: "git_history",
		Status:   schema.StatusSucceeded,
		Commits:  commits,
	}, nil
}

func (a *GitAdapter) getRecentCommits(ctx context.Context, repoPath string, limit int) ([]schema.Commit, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", repoPath, "log",
		"--format=%H|%s|%an|%aI",
		"--no-renames",
		"-n", strconv.Itoa(limit),
	)
	output, err := cmd.Output()
	if err != nil {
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
