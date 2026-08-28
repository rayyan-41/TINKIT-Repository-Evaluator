package adapters

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

func TestTruffleHogAdapter_Properties(t *testing.T) {
	a := NewTruffleHogAdapter()
	if a.Name() != "trufflehog" {
		t.Errorf("expected trufflehog, got %q", a.Name())
	}
	if a.Category() != "secrets" {
		t.Errorf("expected secrets, got %q", a.Category())
	}
}

func TestTruffleHogAdapter_IsApplicable(t *testing.T) {
	a := NewTruffleHogAdapter()

	check := &schema.TinkitCheck{
		Applicability: map[string]schema.ApplicabilityEntry{
			"secrets": {Status: schema.ApplicableYes},
		},
	}
	if !a.IsApplicable(check) {
		t.Error("expected applicable when secrets is applicable")
	}

	check2 := &schema.TinkitCheck{
		Applicability: map[string]schema.ApplicabilityEntry{
			"secrets": {Status: schema.ApplicableNo},
		},
	}
	if a.IsApplicable(check2) {
		t.Error("expected not applicable when secrets is not_applicable")
	}
}

func TestParseTruffleHogOutput_NoSecrets(t *testing.T) {
	findings, err := parseTruffleHogOutput([]byte(""), ".")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(findings) != 0 {
		t.Errorf("expected 0 findings, got %d", len(findings))
	}
}

// The fixture is real `trufflehog filesystem --json` output over
// fixture-python-fastapi, reduced to the fields the parser reads so no raw
// secret value is carried in the repository.
func TestParseTruffleHogOutput_RealOutput(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "trufflehog_fastapi.jsonl"))
	if err != nil {
		t.Fatalf("reading fixture: %v", err)
	}

	repoPath := `D:\Code Repositories\_Github-Repository\TINKIT-Repository-Evaluator\fixtures\fixture-python-fastapi`
	findings, err := parseTruffleHogOutput(data, repoPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(findings) != 1 {
		t.Fatalf("expected 1 finding, got %d", len(findings))
	}

	f := findings[0]
	if f.File != "auth/routes.py" {
		t.Errorf("expected a repo-relative forward-slash path, got %q", f.File)
	}
	// The line number lives under SourceMetadata. The struct used to read it
	// from a top-level "Location" field TruffleHog has never emitted, so every
	// secret was reported at line 0.
	if f.LineStart != 30 {
		t.Errorf("expected line 30, got %d", f.LineStart)
	}
	// rule_id used to carry TruffleHog's numeric DetectorType enum.
	if f.RuleID != "AWS" {
		t.Errorf("expected the readable detector name, got %q", f.RuleID)
	}
	if f.Verified == nil || *f.Verified {
		t.Error("expected verified=false to be recorded, not dropped")
	}
}

func TestParseTruffleHogOutput_NeverCarriesRawSecret(t *testing.T) {
	// Section 6.3: secrets output is a location pointer, never the value.
	const secret = "AKIA3TQ7ZW9KXVBNMLP2"
	input := `{"SourceMetadata":{"Data":{"Filesystem":{"file":"config.py","line":5}}},` +
		`"DetectorType":2,"DetectorName":"AWS","Raw":"` + secret + `",` +
		`"RawV2":"` + secret + `:shhh","Redacted":"` + secret + `","Verified":false}`

	findings, err := parseTruffleHogOutput([]byte(input), ".")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(findings) != 1 {
		t.Fatalf("expected 1 finding, got %d", len(findings))
	}

	f := findings[0]
	for name, field := range map[string]string{
		"message": f.Message, "rule_id": f.RuleID, "file": f.File, "id": f.ID,
	} {
		if strings.Contains(field, secret) {
			t.Errorf("raw secret leaked into %s: %q", name, field)
		}
	}
	if f.File != "config.py" || f.LineStart != 5 {
		t.Errorf("expected config.py:5, got %s:%d", f.File, f.LineStart)
	}
}

// TestIsPlaceholderValue covers the classifier in isolation. The JDBC and
// AWS-secret-key cases are not invented: both were captured by running the
// real trufflehog binary at .tinkit/bin/trufflehog.exe against hand-built
// fixture files reproducing, respectively, the exact template file from the
// benchmark bug report and a realistic AWS credential pair, then copying the
// "Raw" field trufflehog actually emitted. See the report for the exact
// commands.
func TestIsPlaceholderValue(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want bool
	}{
		{"bare CHANGE_ME", "CHANGE_ME", true},
		{"lowercase change_me", "change_me", true},
		{"CHANGEME no underscore", "CHANGEME", true},
		{"YOUR_ prefix", "YOUR_PASSWORD", true},
		{"YOUR_ prefix mixed case", "your_api_key_here", true},
		{"YOURPASSWORD fixed token", "YOURPASSWORD", true},
		{"bare XXX", "XXX", true},
		{"longer X run", "XXXXXXXX", true},
		{"TODO", "TODO", true},
		{"FIXME", "FIXME", true},
		{"bare EXAMPLE", "EXAMPLE", true},
		{"PLACEHOLDER", "PLACEHOLDER", true},
		{"DUMMY", "DUMMY", true},
		{"REPLACE_ME", "REPLACE_ME", true},
		{"angle-bracket template", "<your-password>", true},
		{"bare HOST", "HOST", true},
		{"bare PORT", "PORT", true},
		{"bare USERNAME", "USERNAME", true},
		{"bare PASSWORD", "PASSWORD", true},
		{
			// Real output of `trufflehog filesystem --json` (v3.97.0, JDBC
			// detector) run against a hand-built file containing exactly:
			//   db.url=jdbc:postgresql://HOST:5432/aval_db
			//   db.username=CHANGE_ME
			//   db.password=CHANGE_ME
			//   mail.smtp.username=CHANGE_ME
			//   mail.smtp.password=CHANGE_ME
			// -- the template file from the benchmark bug report. Raw was
			// "jdbc:postgresql://HOST:5432/aval_db"; HOST is one delimited
			// segment of the connection string, not the whole value.
			"real JDBC connection string with placeholder host",
			"jdbc:postgresql://HOST:5432/aval_db",
			true,
		},
		{
			// Real Raw from the same TruffleHog binary's AWS detector run
			// against a hand-built AWS_ACCESS_KEY_ID/AWS_SECRET_ACCESS_KEY
			// pair. A real access key ID: no delimiter to split on, does not
			// equal any placeholder token.
			"real AWS access key id, no delimiters",
			"AKIA3TQ7ZW9KXVBNMLP2",
			false,
		},
		{
			// The realistic-secret risk this classifier was explicitly built
			// to resist: a real secret access key value (well-known AWS
			// example-secret shape, extended so it is not literally the
			// documented placeholder) that contains the substring "EXAMPLE"
			// merged into a longer opaque segment after splitting on "/". A
			// naive strings.Contains(raw, "EXAMPLE") would misclassify this.
			"real secret merely containing EXAMPLE as a substring",
			"wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
			false,
		},
		{
			// Real Raw from the same TruffleHog binary's Postgres connection-
			// string detector run against a hand-built DATABASE_URL with a
			// real-looking user, password, and internal hostname. Every
			// segment is a real value; none is a placeholder token.
			"real postgres connection string, no placeholder segment",
			"postgres://admin:S9x!complexReal2024@db.internal.corp:5432",
			false,
		},
		{
			// A word like "example" embedded in a hyphenated slug must not
			// be pulled out as its own segment: "-" is deliberately not a
			// connection-string delimiter this classifier splits on.
			"hyphenated slug containing example is not split out",
			"my-example-key-8f3a1b2c9d4e5f67ab",
			false,
		},
		{
			// Pinned per fix-round-1 review: a real, filled-in credential
			// sitting next to a still-templated host. The value has an "@",
			// so it has a distinct credential position ("user:realpassword"),
			// and neither segment there is an unambiguous placeholder token
			// -- "USER" and "REALPASSWORD" are not in placeholderTokens, and
			// bareConnectionTokens (which does contain "HOST") is never
			// consulted for the credential position. That the host segment
			// after the "@" literally is the bare word "HOST" must NOT flip
			// the verdict: a live credential makes "not a live credential"
			// false regardless of what the host says. This is the case the
			// first fix round's classifier got wrong (it matched "HOST" as
			// one of several delimited segments with no notion of position),
			// and is the reason isPlaceholderValue splits credential
			// position from host/port position at all.
			"real credential next to a still-templated host is not flagged",
			"user:realpassword@HOST:5432/db",
			false,
		},
		{
			// The mirror image of the case above: an unfilled credential
			// position ("CHANGE_ME:CHANGE_ME") next to a real-looking host.
			// Every credential segment is an unambiguous placeholder token,
			// so the credential position alone -- not the host -- correctly
			// decides this is a placeholder, regardless of what the host is.
			"unfilled credential next to a real host is still flagged",
			"postgres://CHANGE_ME:CHANGE_ME@prod-db.internal.corp:5432/app",
			true,
		},
		{"empty value", "", false},
		{"whitespace only", "   ", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isPlaceholderValue(tt.raw); got != tt.want {
				t.Errorf("isPlaceholderValue(%q) = %v, want %v", tt.raw, got, tt.want)
			}
		})
	}
}

// TestParseTruffleHogOutput_PlaceholderClassification covers requirement (a)
// and (b) from the task brief: a real credential is reported unchanged with
// no placeholder key in its JSON, and a CHANGE_ME-shaped value is marked
// placeholder:true with a message that says so. Lines are hand-constructed by
// copying the real fixture's exact field structure (testdata/
// trufflehog_fastapi.jsonl) and substituting only DetectorName/Raw/file/line,
// per the task brief's rule for hand-built fixture lines.
func TestParseTruffleHogOutput_PlaceholderClassification(t *testing.T) {
	const realSecret = "AKIA3TQ7ZW9KXVBNMLP2"
	input := `{"SourceMetadata":{"Data":{"Filesystem":{"file":"auth/routes.py","line":30}}},` +
		`"DetectorType":2,"DetectorName":"AWS","Raw":"` + realSecret + `","Verified":false}` + "\n" +
		`{"SourceMetadata":{"Data":{"Filesystem":{"file":"src/main/resources/aval.properties.template","line":1}}},` +
		`"DetectorType":10,"DetectorName":"JDBC","Raw":"jdbc:postgresql://HOST:5432/aval_db","Verified":false}`

	findings, err := parseTruffleHogOutput([]byte(input), ".")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(findings) != 2 {
		t.Fatalf("expected 2 findings, got %d", len(findings))
	}

	real := findings[0]
	if real.Placeholder != nil {
		t.Errorf("real credential finding must carry no placeholder field, got %v", *real.Placeholder)
	}
	if real.Message != "potential secret detected (AWS)" {
		t.Errorf("unexpected message for real credential: %q", real.Message)
	}
	marshalled, err := json.Marshal(real)
	if err != nil {
		t.Fatalf("marshalling real finding: %v", err)
	}
	if strings.Contains(string(marshalled), "placeholder") {
		t.Errorf("real credential finding JSON must omit the placeholder key entirely: %s", marshalled)
	}

	tmpl := findings[1]
	if tmpl.Placeholder == nil || !*tmpl.Placeholder {
		t.Fatalf("expected the template file's finding to be marked placeholder:true, got %v", tmpl.Placeholder)
	}
	if tmpl.Message != "placeholder value, not a live credential (JDBC)" {
		t.Errorf("unexpected placeholder message: %q", tmpl.Message)
	}
	// Requirement (c): the raw connection string, and the real secret from
	// the other line, must never appear in either finding's marshalled JSON.
	tmplJSON, err := json.Marshal(tmpl)
	if err != nil {
		t.Fatalf("marshalling template finding: %v", err)
	}
	for _, forbidden := range []string{"jdbc:postgresql://HOST:5432/aval_db", realSecret} {
		if strings.Contains(string(marshalled), forbidden) || strings.Contains(string(tmplJSON), forbidden) {
			t.Errorf("raw secret value leaked into marshalled finding JSON: looked for %q", forbidden)
		}
	}
}

// TestParseTruffleHogOutput_LiteralChangeMe covers the requirement's plainest
// case -- a bare "CHANGE_ME" Raw value, as db.password=CHANGE_ME would
// produce were TruffleHog's generic-secret detector to fire on it -- through
// the full parse pipeline, not only through the isPlaceholderValue unit.
func TestParseTruffleHogOutput_LiteralChangeMe(t *testing.T) {
	input := `{"SourceMetadata":{"Data":{"Filesystem":{"file":"src/main/resources/aval.properties.template","line":2}}},` +
		`"DetectorType":18,"DetectorName":"Generic","Raw":"CHANGE_ME","Verified":false}`

	findings, err := parseTruffleHogOutput([]byte(input), ".")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(findings) != 1 {
		t.Fatalf("expected 1 finding, got %d", len(findings))
	}

	f := findings[0]
	if f.Placeholder == nil || !*f.Placeholder {
		t.Fatalf("expected a bare CHANGE_ME finding to be marked placeholder:true, got %v", f.Placeholder)
	}
	if f.Message != "placeholder value, not a live credential (Generic)" {
		t.Errorf("unexpected placeholder message: %q", f.Message)
	}
	marshalled, err := json.Marshal(f)
	if err != nil {
		t.Fatalf("marshalling finding: %v", err)
	}
	if strings.Contains(string(marshalled), "CHANGE_ME") {
		t.Errorf("raw value leaked into marshalled finding JSON: %s", marshalled)
	}
}

func TestWriteExcludeFile(t *testing.T) {
	// --exclude-paths names a file of newline-separated regexes, not a
	// pattern. Passing the patterns straight through handed TruffleHog a
	// filename it could not open and the exclusions did nothing.
	path, cleanup, err := writeExcludeFile([]string{"vendor/", "*.min.js"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer cleanup()

	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading exclude file: %v", err)
	}
	lines := strings.Fields(string(body))
	if len(lines) != 2 {
		t.Fatalf("expected 2 regexes, got %d: %q", len(lines), body)
	}
	if strings.Contains(string(body), "*.min.js") {
		t.Error("expected the glob to be translated to a regex")
	}

	empty, _, err := writeExcludeFile(nil)
	if err != nil || empty != "" {
		t.Errorf("expected no file for no patterns, got %q (%v)", empty, err)
	}
}
