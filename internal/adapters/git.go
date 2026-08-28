package adapters

import (
	"context"
	"os/exec"
	"sort"
	"strconv"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/pathfilter"
	"github.com/rayyan-41/Tinkit/internal/schema"
)

// fileChurnTopN caps the emitted ranking at the 20 most-touched files in the
// 50-commit window. The window is small enough that a full per-file listing
// would rarely be much shorter than the commit list itself; a fixed top-N
// keeps the shard a quick answer to "what changed the most" rather than a
// second copy of `git log --stat`.
const fileChurnTopN = 20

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

	commits, churn, err := a.getRecentCommits(ctx, repoPath, 50)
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
		Category:  "git_history",
		Status:    schema.StatusSucceeded,
		Commits:   commits,
		FileChurn: churn,
	}, nil
}

// isWorkTree reports whether repoPath is inside a git working copy.
func (a *GitAdapter) isWorkTree(ctx context.Context, repoPath string) bool {
	cmd := exec.CommandContext(ctx, "git", "-C", repoPath, "rev-parse", "--is-inside-work-tree")
	output, err := cmd.Output()
	return err == nil && strings.TrimSpace(string(output)) == "true"
}

// getRecentCommits also aggregates a file-churn ranking across the window it
// walks, because getFilesChanged already fetches every changed filename per
// commit to compute Commit.FilesChanged (below) and used to discard the
// names once counted -- forcing a consumer that wanted per-file data to
// re-run the equivalent of `git diff-tree` itself. Building the ranking here,
// alongside the count, costs zero additional git invocations.
func (a *GitAdapter) getRecentCommits(ctx context.Context, repoPath string, limit int) ([]schema.Commit, []schema.FileChurnEntry, error) {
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
			return nil, nil, nil
		}
		return nil, nil, err
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	var commits []schema.Commit
	churn := make(map[string]int)

	for _, line := range lines {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "|", 4)
		if len(parts) < 4 {
			continue
		}

		files := a.getFilesChanged(ctx, repoPath, parts[0])
		for _, f := range files {
			churn[f]++
		}

		commits = append(commits, schema.Commit{
			SHA:          parts[0],
			Message:      parts[1],
			Author:       parts[2],
			Date:         parts[3],
			FilesChanged: len(files),
		})
	}

	return commits, rankFileChurn(churn), nil
}

// getFilesChanged returns the paths git diff-tree reports for sha, so the
// caller can both count them (Commit.FilesChanged) and fold them into the
// churn ranking without a second git call.
func (a *GitAdapter) getFilesChanged(ctx context.Context, repoPath, sha string) []string {
	cmd := exec.CommandContext(ctx, "git", "-C", repoPath, "diff-tree",
		"--no-commit-id", "-r", "--name-only", sha,
	)
	output, err := cmd.Output()
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	files := make([]string, 0, len(lines))
	for _, l := range lines {
		if l == "" {
			continue
		}
		// git diff-tree emits forward slashes on every platform it runs on,
		// but pathfilter.Slash is the rule for tool output regardless
		// (AGENTS.md invariant 4): filepath.ToSlash is a no-op wherever the
		// host separator is already "/", so a path captured on Windows would
		// pass through unchanged there and only break on Linux CI -- the
		// exact failure mode invariant 4 exists to prevent, and skipping the
		// normalization here would reintroduce it for this one field.
		files = append(files, pathfilter.Slash(l))
	}
	return files
}

// rankFileChurn sorts the per-file commit counts into GitHistoryShard's
// FileChurn ranking and truncates to fileChurnTopN. Ties broken on path are
// not cosmetic: two files touched the same number of times in the window
// would otherwise order however Go's map iteration happened to visit them,
// which is randomized per run -- a determinism break (section 2.1) baked
// straight into the shard.
func rankFileChurn(counts map[string]int) []schema.FileChurnEntry {
	if len(counts) == 0 {
		return nil
	}

	entries := make([]schema.FileChurnEntry, 0, len(counts))
	for path, n := range counts {
		entries = append(entries, schema.FileChurnEntry{Path: path, Commits: n})
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Commits != entries[j].Commits {
			return entries[i].Commits > entries[j].Commits
		}
		return entries[i].Path < entries[j].Path
	})

	if len(entries) > fileChurnTopN {
		entries = entries[:fileChurnTopN]
	}
	return entries
}
