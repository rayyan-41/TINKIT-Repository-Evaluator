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

		// Classify result.Raw in memory only -- never assign it, or anything
		// derived from its content, to a field that gets marshalled. The
		// ruling that permits this (task brief, controller): §6.3 forbids
		// EMITTING the raw value, not reading it to decide what to say about
		// it. isPlaceholderValue returns a bool; nothing about the value
		// itself crosses out of this function.
		message := "potential secret detected (" + result.detector() + ")"
		var placeholder *bool
		if isPlaceholderValue(result.Raw) {
			message = "placeholder value, not a live credential (" + result.detector() + ")"
			placeholder = boolPtr(true)
		}

		findings = append(findings, schema.Finding{
			ID:          schema.ComputeFindingID("secrets", "trufflehog", result.detector(), file, "secret_detected"),
			SourceTool:  "trufflehog",
			RuleID:      result.detector(),
			File:        file,
			LineStart:   lineNum,
			LineEnd:     lineNum,
			Message:     message,
			Verified:    &verified,
			Placeholder: placeholder,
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

// placeholderTokens are the dummy values a template config file leaves in
// place of a credential. Every entry is matched as an exact whole token by
// isPlaceholderToken -- never as strings.Contains(raw, token). A substring
// check on a word like EXAMPLE would also match inside a real high-entropy
// secret that merely happens to contain that word as a fragment (verified
// against the real trufflehog binary: an AWS secret access key ending in
// "...bPxRfiCYEXAMPLEKEY" must NOT be flagged). Restricting every comparison
// to a full trimmed value, or a full delimiter-bounded segment of one, is
// what keeps a placeholder word embedded in a longer opaque string from
// matching.
var placeholderTokens = map[string]bool{
	"CHANGE_ME":    true,
	"CHANGEME":     true,
	"YOURPASSWORD": true,
	"TODO":         true,
	"FIXME":        true,
	"EXAMPLE":      true,
	"PLACEHOLDER":  true,
	"DUMMY":        true,
	"REPLACE_ME":   true,
	"HOST":         true,
	"PORT":         true,
	"USERNAME":     true,
	"PASSWORD":     true,
}

// isPlaceholderValue classifies a TruffleHog Raw value as an unfilled
// template rather than a live credential.
//
// This exists because a real repository shipped a template file containing
// only
//
//	db.url=jdbc:postgresql://HOST:5432/aval_db
//	db.username=CHANGE_ME
//	db.password=CHANGE_ME
//
// with no live credential anywhere in it, and TruffleHog's JDBC detector --
// confirmed by running the real binary at .tinkit/bin/trufflehog.exe against
// that exact content, not guessed -- reports Raw as the whole connection
// string "jdbc:postgresql://HOST:5432/aval_db". A consuming agent read the
// unmarked finding, TruffleHog's only output for the repo, as "potential
// secret detected" and concluded no hardcoded credentials existed -- the
// opposite of true, since a real password elsewhere in the same repo went
// unreported by a separate bug. A false positive that displaces attention
// from a real finding is the most damaging output this tool can produce, so
// the finding is kept, not dropped: §2.2's four-state discipline argues for
// saying why rather than going silent, the same reasoning that keeps
// not_applicable distinct from failed.
func isPlaceholderValue(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	upper := strings.ToUpper(trimmed)

	if isPlaceholderToken(upper) {
		return true
	}

	// A connection string embeds its placeholder inside real syntax --
	// "jdbc:postgresql://HOST:5432/aval_db" is not itself equal to "HOST",
	// so the whole-value check above never fires for it. Splitting on the
	// delimiters an actual JDBC/database connection string is built from
	// (scheme:user:pass@host:port/db) and running the same exact-token rule
	// over each resulting segment catches that case without weakening the
	// rule to a substring match: "aval_db" and "5432" simply match nothing
	// and are ignored; "HOST" matches whole. Deliberately NOT splitting on
	// "-" or "." keeps a real secret that embeds a word like "example" as
	// part of a hyphenated or dotted slug (e.g. a real token with an
	// "example.com"-shaped fragment) from ever being handed to
	// isPlaceholderToken as its own bare segment.
	for _, segment := range strings.FieldsFunc(upper, isConnectionStringDelimiter) {
		if isPlaceholderToken(segment) {
			return true
		}
	}
	return false
}

// isPlaceholderToken reports whether an already-uppercased, already-trimmed
// value is itself a placeholder. Every branch is an exact-match or
// prefix/wrapper check on the whole string -- never Contains -- for the
// reason given on isPlaceholderValue.
func isPlaceholderToken(s string) bool {
	if placeholderTokens[s] {
		return true
	}
	// YOUR_ is a prefix, not a fixed token: YOUR_PASSWORD, YOUR_API_KEY,
	// YOUR_DB_HOST_HERE are all templates for a value nobody filled in.
	if strings.HasPrefix(s, "YOUR_") {
		return true
	}
	// <your-password>-shaped angle-bracket templates.
	if len(s) > 2 && strings.HasPrefix(s, "<") && strings.HasSuffix(s, ">") {
		return true
	}
	// A bare run of 3+ X's ("XXX", "XXXXXXXX") is as much TruffleHog
	// detectors' own stock redaction filler as a human template author's.
	if len(s) >= 3 && strings.Trim(s, "X") == "" {
		return true
	}
	return false
}

// isConnectionStringDelimiter matches the syntax characters a JDBC or
// generic database connection string is built from: scheme:user:pass@host:
// port/database. Deliberately excludes "-" and "." -- see isPlaceholderValue.
func isConnectionStringDelimiter(r rune) bool {
	return r == ':' || r == '/' || r == '@'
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
