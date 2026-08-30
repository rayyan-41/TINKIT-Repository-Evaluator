package adapters

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/pathfilter"
	"github.com/rayyan-41/Tinkit/internal/schema"
	"github.com/rayyan-41/Tinkit/internal/tools"
)

type SemgrepAdapter struct{}

func NewSemgrepAdapter() *SemgrepAdapter {
	return &SemgrepAdapter{}
}

func (a *SemgrepAdapter) Name() string {
	return "semgrep"
}

func (a *SemgrepAdapter) Category() string {
	return "security"
}

func (a *SemgrepAdapter) IsApplicable(check *schema.TinkitCheck) bool {
	entry, ok := check.Applicability["security"]
	return ok && entry.Status.ShouldRun()
}

func (a *SemgrepAdapter) Run(ctx context.Context, repoPath string, opts RunOptions) (*CategoryResult, error) {
	if opts.FastMode() {
		return SkippedForMode("security", opts.Mode), nil
	}

	bin, engine, installed := lookupSemgrepEngine(opts)
	if !installed {
		return ToolNotInstalled("security", "opengrep", tools.InstallHint("opengrep")), nil
	}

	rules := opts.SecurityRules
	if rules == "" {
		rules = DefaultSecurityRules
	}
	datasetVersion := rulesetDatasetVersion(rules)

	cmd := exec.CommandContext(ctx, bin, semgrepScanArgs(repoPath, opts, opts.SecurityRules)...)
	output, err := cmd.Output()
	if err != nil {
		// A network failure fetching the "auto" ruleset is not a scan
		// failure -- the adapter was never given a local ruleset, so the
		// stage's precondition was unmet. Reclassifying to not_applicable
		// lets the seven other categories survive an air-gapped machine
		// or a transient registry outage, instead of aborting the entire
		// scan with exit code 3.
		if isNetworkRulesetFailure(rules, err) {
			return &CategoryResult{
				Category: "security",
				Status:   schema.StatusNotApplicable,
				Reason:   `security.rules is "auto", which fetches the community ruleset over the network, and the fetch failed. Set security.rules to a local ruleset directory for offline or reproducible runs.`,
			}, nil
		}
		return &CategoryResult{
			Category: "security",
			Status:   schema.StatusFailed,
			Reason:   commandFailureReason(err),
		}, nil
	}

	findings, err := parseSemgrepOutput(output, repoPath, engine)
	if err != nil {
		return &CategoryResult{
			Category: "security",
			Status:   schema.StatusFailed,
			Reason:   "parsing semgrep output: " + err.Error(),
		}, nil
	}

	status := schema.StatusSucceededEmpty
	if len(findings) > 0 {
		status = schema.StatusSucceeded
	}

	return &CategoryResult{
		Category:       "security",
		Status:         status,
		Findings:       findings,
		DatasetVersion: datasetVersion,
		DatasetTool:    engine,
	}, nil
}

type semgrepResult struct {
	Results []struct {
		CheckID string `json:"check_id"`
		Path    string `json:"path"`
		Start   struct {
			Line int `json:"line"`
		} `json:"start"`
		End struct {
			Line int `json:"line"`
		} `json:"end"`
		Extra struct {
			Message  string `json:"message"`
			Severity string `json:"severity"`
			Metadata struct {
				CWE []string `json:"cwe"`
			} `json:"metadata"`
		} `json:"extra"`
	} `json:"results"`
}

func parseSemgrepOutput(output []byte, repoPath, sourceTool string) ([]schema.Finding, error) {
	var result semgrepResult
	if err := json.Unmarshal(output, &result); err != nil {
		return nil, err
	}

	var findings []schema.Finding
	for _, r := range result.Results {
		path := pathfilter.Relative(repoPath, r.Path)
		snippet := r.CheckID + "|" + path
		severity := semgrepSeverity(r.Extra.Severity)

		cwe := r.Extra.Metadata.CWE
		if cwe == nil {
			cwe = []string{}
		}

		findings = append(findings, schema.Finding{
			ID:         schema.ComputeFindingID("security", "semgrep", r.CheckID, path, snippet),
			SourceTool: sourceTool,
			RuleID:     r.CheckID,
			Severity:   severity,
			CWE:        cwe,
			File:       path,
			LineStart:  r.Start.Line,
			LineEnd:    r.End.Line,
			Message:    r.Extra.Message,
		})
	}

	return findings, nil
}

// lookupSemgrepEngine resolves the SAST engine to run, preferring the one
// Tinkit installs.
//
// opengrep is the maintained open-source fork of Semgrep's OSS engine: same
// command line, same JSON. Semgrep itself publishes no release binaries and
// has no native Windows build at all, so it cannot be Tinkit's default without
// leaving two of eight categories permanently unavailable to a Windows user.
// A semgrep already on PATH is still honoured.
//
// The returned name is recorded as the finding's source_tool, so output says
// which engine actually produced it.
func lookupSemgrepEngine(opts RunOptions) (bin, engine string, installed bool) {
	for _, name := range []string{"opengrep", "semgrep"} {
		if path, ok := opts.Lookup(name); ok {
			return path, name, true
		}
	}
	return "", "opengrep", false
}

// semgrepScanArgs builds the shared command line for the security and
// call-graph stages.
func semgrepScanArgs(repoPath string, opts RunOptions, config string) []string {
	if config == "" {
		config = DefaultSecurityRules
	}
	args := []string{"scan", "--json", "--quiet", "--config", config}
	// --exclude takes a glob, which is the shape Tinkit's exclude patterns are
	// already in.
	for _, excl := range opts.ExcludePatterns {
		args = append(args, "--exclude", excl)
	}
	return append(args, repoPath)
}

// DefaultSecurityRules is the ruleset the SAST engine runs with when the config
// names none.
//
// The manifest now records which ruleset actually ran (dataset_version on the
// security tool_versions entry), so a consumer can tell whether two scans are
// comparable. When security.rules is "auto" -- the default -- the ruleset is
// fetched over the network at scan time and is therefore unpinned: the
// byte-identical guarantee in section 2.1 does not cover the security category
// until security.rules points at a local directory whose contents are
// version-controlled alongside the repository.
const DefaultSecurityRules = "auto"

// semgrepSeverity maps the engine's ERROR/WARNING/INFO/CRITICAL scale onto
// the five severity bands (critical/high/medium/low/unknown) defined in
// schema.ValidSeverities.
//
// It previously passed the raw value through lowercased, so a security finding
// read "error" while a dependency finding of comparable seriousness read
// "high" -- the same field meaning two different things depending on which
// stage produced it. CRITICAL was also folded into high, so a consumer asking
// "how many high-severity findings?" silently missed every finding whose
// underlying tool drew the distinction. Both adapters now route through
// schema.NormalizeSeverity so the vocabulary is defined in exactly one place.
func semgrepSeverity(s string) string {
	return schema.NormalizeSeverity(s)
}

// rulesetDatasetVersion reports the identity of the ruleset the security
// adapter will run with, so the manifest can record it.
//
// When security.rules names a local path that exists on disk -- a directory
// of .yaml/.yml rule files, or a single rule file -- the identity is a
// sha256 digest of those files. The digest covers the relative slash path
// and then the bytes of each file, in sorted path order, so it is
// identical on Windows and Linux (pathfilter.Slash, never filepath.ToSlash:
// a digest that differed by host separator would read as a determinism
// break when nothing changed). When security.rules is "auto" or anything
// else that does not resolve to a local path, the identity is a marker
// that the ruleset was fetched over the network and is therefore unpinned.
func rulesetDatasetVersion(rules string) string {
	if isLocalRulesPath(rules) {
		return digestLocalRules(rules)
	}
	return "auto (unpinned: resolved over the network at scan time)"
}

// isLocalRulesPath reports whether rules resolves to something on disk:
// a directory, or a .yaml/.yml file.
func isLocalRulesPath(rules string) bool {
	info, err := os.Stat(rules)
	if err != nil {
		return false
	}
	if info.IsDir() {
		return true
	}
	ext := strings.ToLower(filepath.Ext(rules))
	return ext == ".yaml" || ext == ".yml"
}

// digestLocalRules produces a sha256 digest of the rule files under the
// given path. For a directory, it walks all .yaml/.yml files in sorted
// path order, hashing the relative slash path and then the file bytes.
// For a single file, it hashes just the file bytes.
//
// pathfilter.Slash is used -- never filepath.ToSlash -- so the digest is
// identical on Windows and Linux. A digest that differed by host
// separator would read as a determinism break when nothing changed; that
// exact class of bug is why the rule exists.
func digestLocalRules(rules string) string {
	h := sha256.New()

	info, err := os.Stat(rules)
	if err != nil {
		return ""
	}

	var files []string
	if info.IsDir() {
		entries, err := os.ReadDir(rules)
		if err != nil {
			return ""
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if ext == ".yaml" || ext == ".yml" {
				files = append(files, filepath.Join(rules, e.Name()))
			}
		}
		sort.Strings(files)
	} else {
		files = []string{rules}
	}

	for _, f := range files {
		rel, err := filepath.Rel(rules, f)
		if err != nil {
			rel = filepath.Base(f)
		}
		slashPath := pathfilter.Slash(rel)
		fmt.Fprintf(h, "%s", slashPath)

		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		h.Write(data)
	}

	return fmt.Sprintf("sha256:%x", h.Sum(nil))[:20]
}

// isNetworkRulesetFailure reports whether a command failure was caused by
// the SAST engine's inability to fetch the "auto" ruleset over the
// network. Only this specific cause is reclassified to not_applicable;
// a rule syntax error, a crash, a timeout, or an OOM stays failed.
//
// The match is on whole phrases, not on single words. The first version
// of this function matched any stderr containing "http", "timeout",
// "resolve", "fetch" or "download", which is text that appears in a
// great many unrelated engine errors -- a crash whose stderr merely
// quoted a URL would have been reported as not_applicable, and the scan
// would have exited 0 saying nothing was wrong with the security stage.
// Reclassifying a genuine failure into "we did not look" is the silent
// failure this whole change set exists to remove, so the cost of a false
// positive here is much higher than the cost of a false negative: an
// unrecognised network message stays failed, which is loud and correct.
func isNetworkRulesetFailure(rules string, err error) bool {
	if rules != "" && rules != DefaultSecurityRules {
		return false
	}

	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return false
	}
	stderr := strings.ToLower(string(exitErr.Stderr))

	// Phrases the engine and its HTTP stack emit when the registry cannot
	// be reached. Each names a transport or resolution failure explicitly;
	// none of them can be produced by a rule that merely mentions a URL.
	networkPhrases := []string{
		"failed to download config",
		"failed to download rules",
		"failed to fetch",
		"could not fetch",
		"unable to fetch",
		"error fetching",
		"failed to connect",
		"connection refused",
		"connection reset",
		"connection timed out",
		"network is unreachable",
		"temporary failure in name resolution",
		"name or service not known",
		"no such host",
		"could not reach the registry",
		"unable to reach the registry",
	}
	for _, phrase := range networkPhrases {
		if strings.Contains(stderr, phrase) {
			return true
		}
	}
	return false
}
