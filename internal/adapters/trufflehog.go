package adapters

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/pathfilter"
	"github.com/rayyan-41/Tinkit/internal/schema"
	"github.com/rayyan-41/Tinkit/internal/tools"
)

type TruffleHogAdapter struct{}

func NewTruffleHogAdapter() *TruffleHogAdapter {
	return &TruffleHogAdapter{}
}

func (a *TruffleHogAdapter) Name() string {
	return "trufflehog"
}

func (a *TruffleHogAdapter) Category() string {
	return "secrets"
}

func (a *TruffleHogAdapter) IsApplicable(check *schema.TinkitCheck) bool {
	entry, ok := check.Applicability["secrets"]
	return ok && entry.Status.ShouldRun()
}

func (a *TruffleHogAdapter) Run(ctx context.Context, repoPath string, opts RunOptions) (*CategoryResult, error) {
	bin, installed := opts.Lookup("trufflehog")
	if !installed {
		return ToolNotInstalled("secrets", "trufflehog", tools.InstallHint("trufflehog")), nil
	}

	args := []string{
		"filesystem",
		// TruffleHog checks for a newer release on every run and replaces its
		// own executable in place. That silently defeats the whole point of
		// pinning it in tinkit.lock (section 9) -- the binary the lockfile
		// describes is not the binary that runs -- and on Windows it fails
		// noisily mid-scan trying to move a file across volumes.
		"--no-update",
		// Verification sends every candidate secret to the issuing provider's
		// API to see whether it is live. That is a network call per candidate,
		// it is not reproducible, and it transmits the repository's secrets to
		// third parties as a side effect of analysis. Tinkit reports the
		// finding and records that it did not verify it.
		"--no-verification",
		"--json",
	}
	// --exclude-paths names a *file* of newline-separated regexes, not a
	// pattern. Passing the patterns directly handed TruffleHog a filename it
	// could not open, and the exclusions did nothing.
	if excludeFile, cleanup, err := writeExcludeFile(opts.ExcludePatterns); err == nil && excludeFile != "" {
		defer cleanup()
		args = append(args, "--exclude-paths", excludeFile)
	}
	args = append(args, repoPath)

	cmd := exec.CommandContext(ctx, bin, args...)
	// TruffleHog writes its progress log to stderr as JSON lines; only stdout
	// carries results.
	output, err := cmd.Output()
	if err != nil {
		// Exit 1 was treated as "ran, found nothing". It is TruffleHog's
		// generic error code -- an unreadable path, a bad flag, a crash -- so
		// every one of those was reported as a clean repository.
		return &CategoryResult{
			Category: "secrets",
			Status:   schema.StatusFailed,
			Reason:   commandFailureReason(err),
		}, nil
	}

	findings, err := parseTruffleHogOutput(output, repoPath)
	if err != nil {
		return &CategoryResult{
			Category: "secrets",
			Status:   schema.StatusFailed,
			Reason:   "parsing trufflehog output: " + err.Error(),
		}, nil
	}

	status := schema.StatusSucceededEmpty
	if len(findings) > 0 {
		status = schema.StatusSucceeded
	}

	return &CategoryResult{
		Category: "secrets",
		Status:   status,
		Findings: findings,
	}, nil
}

type truffleHogResult struct {
	SourceMetadata struct {
		Data struct {
			Filesystem struct {
				File string `json:"file"`
				// The line number lives here. The struct used to read it from
				// a top-level "Location" field that TruffleHog has never
				// emitted, so every secret was reported at line 0.
				Line int `json:"line"`
			} `json:"filesystem"`
		} `json:"Data"`
	} `json:"SourceMetadata"`
	// DetectorName is the readable name ("AWS"). DetectorType is its numeric
	// enum value, which is what used to end up in rule_id.
	DetectorName string `json:"DetectorName"`
	DetectorType int    `json:"DetectorType"`
	Raw          string `json:"Raw"`
	Verified     bool   `json:"Verified"`
}

func parseTruffleHogOutput(output []byte, repoPath string) ([]schema.Finding, error) {
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	var findings []schema.Finding

	for _, line := range lines {
		if line == "" {
			continue
		}

		var result truffleHogResult
		if err := json.Unmarshal([]byte(line), &result); err != nil {
			continue
		}

		// CRITICAL: Never include the raw secret value in findings.
		// Per §6.3: output is location pointer only.
		file := pathfilter.Relative(repoPath, result.SourceMetadata.Data.Filesystem.File)
		lineNum := result.SourceMetadata.Data.Filesystem.Line

		verified := result.Verified

		findings = append(findings, schema.Finding{
			ID:         schema.ComputeFindingID("secrets", "trufflehog", result.detector(), file, "secret_detected"),
			SourceTool: "trufflehog",
			RuleID:     result.detector(),
			File:       file,
			LineStart:  lineNum,
			LineEnd:    lineNum,
			Message:    "potential secret detected (" + result.detector() + ")",
			Verified:   &verified,
		})
	}

	return findings, nil
}

// detector returns the readable detector name, falling back to the numeric
// type when TruffleHog omits it.
func (r truffleHogResult) detector() string {
	if r.DetectorName != "" {
		return r.DetectorName
	}
	return "detector-" + strconv.Itoa(r.DetectorType)
}

// writeExcludeFile materializes the exclude patterns as the regex file
// TruffleHog's --exclude-paths expects, returning the path and a cleanup func.
func writeExcludeFile(patterns []string) (string, func(), error) {
	if len(patterns) == 0 {
		return "", func() {}, nil
	}

	f, err := os.CreateTemp("", "tinkit-trufflehog-exclude-*.txt")
	if err != nil {
		return "", func() {}, err
	}
	cleanup := func() { os.Remove(f.Name()) }

	var b strings.Builder
	for _, p := range patterns {
		b.WriteString(pathfilter.GlobToRegex(p))
		b.WriteString("\n")
	}
	if _, err := f.WriteString(b.String()); err != nil {
		f.Close()
		cleanup()
		return "", func() {}, err
	}
	if err := f.Close(); err != nil {
		cleanup()
		return "", func() {}, err
	}
	return f.Name(), cleanup, nil
}
