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

// bareConnectionTokens are single generic words that only ever occupy a real
// connection string's host or port slot -- a live username or password is
// never literally the string "host". They are checked only against a value
// with no distinct credential slot (splitConnectionPositions' remainder) and
// never against a credential-position segment; see isPlaceholderValue for why.
var bareConnectionTokens = map[string]bool{
	"HOST":     true,
	"PORT":     true,
	"USERNAME": true,
	"PASSWORD": true,
}

// placeholderTokens are the unambiguous dummy values a template config file
// leaves in place of a credential -- unlike bareConnectionTokens, these are
// specific enough to mark a value as unfilled no matter which position they
// occupy. Every entry here, and every bareConnectionTokens entry, is matched
// as an exact whole token -- never as strings.Contains(raw, token). A
// substring check on a word like EXAMPLE would also match inside a real
// high-entropy secret that merely happens to contain that word as a fragment
// (verified against the real trufflehog binary: an AWS secret access key
// ending in "...bPxRfiCYEXAMPLEKEY" must NOT be flagged). Restricting every
// comparison to a full trimmed value, or a full delimiter-bounded segment of
// one, is what keeps a placeholder word embedded in a longer opaque string
// from matching.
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
//
// The first fix round marked a compound value a placeholder the moment ANY
// delimited segment matched a dummy token, with no regard for where in the
// value that segment sat. That let a real, filled-in commit --
// "user:realpassword@HOST:5432/db", a developer who supplied a genuine
// credential but left the templated host untouched -- get the message "not a
// live credential", a stronger and more dangerous false claim than the bug
// this file exists to fix (the ruling on that fix round's review: a false
// "placeholder" is worse than the ambiguous "potential secret detected" it
// replaces, because it tells a reader there is definitely nothing live here).
// A live credential in the credential position makes that message false
// regardless of what the host segment says, so when the value has a distinct
// credential slot (there is an "@"), that slot alone decides the verdict:
// every segment in it must be an unambiguous placeholder token for the value
// to be marked placeholder, and the position-dependent words in
// bareConnectionTokens are never consulted for it. Only a value with no
// credential slot at all -- like the ground-truth JDBC case, which never
// embeds a username or password to begin with -- falls through to checking
// its remainder (host/port/database) for either kind of token.
func isPlaceholderValue(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	upper := strings.ToUpper(trimmed)

	if isPlaceholderToken(upper) {
		return true
	}

	credSegments, remainderSegments, hasCredentialPosition := splitConnectionPositions(upper)

	if hasCredentialPosition {
		// A live credential could be sitting right here; whatever the host
		// segment says is irrelevant to that question. Mark this a
		// placeholder only if every present credential segment is itself
		// unambiguous -- a single real-looking segment (a real username, a
		// real password) means a live credential is present, so the whole
		// value must not be labelled otherwise.
		if len(credSegments) == 0 {
			return false
		}
		for _, seg := range credSegments {
			if !isUnambiguousPlaceholderToken(seg) {
				return false
			}
		}
		return true
	}

	// No "@" means this value never had a distinct credential slot to begin
	// with -- "jdbc:postgresql://HOST:5432/aval_db" never embeds a username
	// or password -- so both kinds of token are checked freely against what
	// remains after stripping the scheme.
	for _, seg := range remainderSegments {
		if isPlaceholderToken(seg) {
			return true
		}
	}
	return false
}

// isPlaceholderToken reports whether an already-uppercased, already-trimmed
// value -- a whole raw value, or a segment from a position with no
// credential-safety concern -- is itself a placeholder, bare connection words
// included.
func isPlaceholderToken(s string) bool {
	if bareConnectionTokens[s] {
		return true
	}
	return isUnambiguousPlaceholderToken(s)
}

// isUnambiguousPlaceholderToken reports whether an already-uppercased,
// already-trimmed value is a placeholder token specific enough to count even
// sitting in a connection string's credential position -- deliberately
// excludes bareConnectionTokens, since HOST/PORT/USERNAME/PASSWORD are only
// ever templates in host/port position (see isPlaceholderValue). Every
// branch is an exact-match or prefix/wrapper check on the whole string --
// never Contains -- for the reason given on placeholderTokens.
func isUnambiguousPlaceholderToken(s string) bool {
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

// splitConnectionPositions divides a connection-string-shaped value into its
// credential position (username/password, between the scheme and the first
// "@") and its remainder (host/port/database, after the "@" -- or, when there
// is no "@" at all, the whole scheme-stripped value). hasCredentialPosition is
// false exactly when the value has no "@": that is the ground-truth JDBC
// shape "jdbc:postgresql://HOST:5432/aval_db", which never had a credential
// slot to begin with, as opposed to "user:realpassword@HOST:5432/db", which
// has one and fills it with real content. See isPlaceholderValue for why that
// distinction is what decides the verdict.
func splitConnectionPositions(upper string) (credSegments, remainderSegments []string, hasCredentialPosition bool) {
	atIdx := strings.Index(upper, "@")
	if atIdx < 0 {
		return nil, splitConnectionSegments(stripConnectionScheme(upper)), false
	}
	credPart := upper[:atIdx]
	remainderPart := upper[atIdx+1:]
	return splitConnectionSegments(stripConnectionScheme(credPart)), splitConnectionSegments(remainderPart), true
}

// stripConnectionScheme drops a leading "scheme:" / "scheme://" prefix
// ("jdbc:postgresql://", "postgres://") so the scheme name itself -- neither
// a placeholder nor a credential -- never enters segment matching.
func stripConnectionScheme(s string) string {
	if idx := strings.Index(s, "//"); idx >= 0 {
		return s[idx+2:]
	}
	return s
}

// splitConnectionSegments splits on the delimiters an actual JDBC/database
// connection string is built from (scheme:user:pass@host:port/db).
// Deliberately NOT "-" or "." -- splitting further would pull a
// placeholder-shaped word like "example" out of a hyphenated or dotted slug
// inside an otherwise-real secret.
func splitConnectionSegments(s string) []string {
	return strings.FieldsFunc(s, isConnectionStringDelimiter)
}

// isConnectionStringDelimiter matches the syntax characters a JDBC or
// generic database connection string is built from: scheme:user:pass@host:
// port/database.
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
