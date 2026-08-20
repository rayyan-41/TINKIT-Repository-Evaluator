package adapters

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSemgrepAdapter_Properties(t *testing.T) {
	a := NewSemgrepAdapter()
	if a.Name() != "semgrep" {
		t.Errorf("expected semgrep, got %q", a.Name())
	}
	if a.Category() != "security" {
		t.Errorf("expected security, got %q", a.Category())
	}
}

// The fixture is real `opengrep scan --json --config auto` output over
// fixtures/fixture-python-fastapi, trimmed to the fields the parser reads. It
// includes the SQL injection deliberately planted in that fixture.
func TestParseSemgrepOutput_RealOpengrep(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "opengrep_fastapi.json"))
	if err != nil {
		t.Fatalf("reading fixture: %v", err)
	}

	// The engine is invoked with an absolute repo path and echoes it back in
	// every finding, so the paths in the fixture are this machine's.
	repoPath := `D:\Code Repositories\_Github-Repository\TINKIT-Repository-Evaluator\fixtures\fixture-python-fastapi`

	findings, err := parseSemgrepOutput(data, repoPath, "opengrep")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(findings) != 2 {
		t.Fatalf("expected 2 findings, got %d", len(findings))
	}

	var sqli *struct {
		file, severity, tool string
		cwe                  []string
	}
	for i := range findings {
		f := findings[i]
		// Absolute host paths would put the scanning machine's directory
		// layout in the report -- as much a determinism break as a timestamp,
		// and useless to anyone reading it elsewhere.
		if strings.Contains(f.File, ":") || strings.Contains(f.File, `\`) {
			t.Errorf("expected a repo-relative forward-slash path, got %q", f.File)
		}
		if f.File == "auth/routes.py" {
			sqli = &struct {
				file, severity, tool string
				cwe                  []string
			}{f.File, f.Severity, f.SourceTool, f.CWE}
		}
	}

	if sqli == nil {
		t.Fatal("expected the planted SQL injection in auth/routes.py")
	}
	// ERROR maps onto the same high/medium/low scale the other categories use,
	// rather than leaking the engine's own vocabulary into the output.
	if sqli.severity != "high" {
		t.Errorf("expected ERROR to map to high, got %q", sqli.severity)
	}
	if sqli.tool != "opengrep" {
		t.Errorf("source_tool must name the engine that ran, got %q", sqli.tool)
	}
	if len(sqli.cwe) == 0 || !strings.Contains(sqli.cwe[0], "CWE-89") {
		t.Errorf("expected CWE-89 on the injection finding, got %v", sqli.cwe)
	}
}

func TestSemgrepSeverityMapping(t *testing.T) {
	cases := map[string]string{
		"ERROR":   "high",
		"WARNING": "medium",
		"INFO":    "low",
		"":        "unknown",
	}
	for in, want := range cases {
		if got := semgrepSeverity(in); got != want {
			t.Errorf("semgrepSeverity(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseSemgrepOutput_Empty(t *testing.T) {
	findings, err := parseSemgrepOutput([]byte(`{"results":[]}`), ".", "opengrep")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(findings) != 0 {
		t.Errorf("expected no findings, got %d", len(findings))
	}
}

func TestLookupSemgrepEngine(t *testing.T) {
	dir := t.TempDir()
	name := "opengrep"
	path := filepath.Join(dir, name)
	if os.PathSeparator == '\\' {
		path += ".exe"
	}
	if err := os.WriteFile(path, []byte("stub"), 0o755); err != nil {
		t.Fatalf("writing stub: %v", err)
	}

	// opengrep is preferred: semgrep publishes no release binaries and has no
	// native Windows build, so it cannot be the default engine.
	_, engine, installed := lookupSemgrepEngine(RunOptions{BinDir: dir})
	if !installed || engine != "opengrep" {
		t.Errorf("expected opengrep, got engine=%q installed=%v", engine, installed)
	}
}

func TestSemgrepScanArgs(t *testing.T) {
	args := semgrepScanArgs("/repo", RunOptions{ExcludePatterns: []string{"vendor/", "*.min.js"}}, "")
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--config "+DefaultSecurityRules) {
		t.Errorf("expected the default ruleset, got %q", joined)
	}
	if !strings.Contains(joined, "--exclude vendor/") || !strings.Contains(joined, "--exclude *.min.js") {
		t.Errorf("expected both exclusions to be passed, got %q", joined)
	}
	if args[len(args)-1] != "/repo" {
		t.Errorf("expected the repo path last, got %q", args[len(args)-1])
	}

	custom := semgrepScanArgs("/repo", RunOptions{}, "./rules")
	if !strings.Contains(strings.Join(custom, " "), "--config ./rules") {
		t.Errorf("expected the configured ruleset to win, got %v", custom)
	}
}
