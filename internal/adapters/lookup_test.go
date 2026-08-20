package adapters

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

func TestLookupPrefersBinDir(t *testing.T) {
	dir := t.TempDir()
	name := "ripgrep-stub"
	path := filepath.Join(dir, name)
	if runtime.GOOS == "windows" {
		path += ".exe"
	}
	if err := os.WriteFile(path, []byte("stub"), 0o755); err != nil {
		t.Fatalf("writing stub: %v", err)
	}

	opts := RunOptions{BinDir: dir}
	got, installed := opts.Lookup(name)
	if !installed {
		t.Fatal("expected the cached binary to be found")
	}
	if got != path {
		t.Errorf("expected the .tinkit/bin copy at %q, got %q", path, got)
	}
}

func TestLookupReportsMissingTool(t *testing.T) {
	opts := RunOptions{BinDir: t.TempDir()}
	// A name no packaging system would ever produce, so the PATH fallback
	// cannot accidentally satisfy it on a developer's machine.
	if _, installed := opts.Lookup("tinkit-no-such-tool-9f3a"); installed {
		t.Error("expected a nonexistent tool to report as not installed")
	}
}

func TestToolNotInstalledIsNotAFailure(t *testing.T) {
	// Section 8 aborts the whole scan on any failed stage. A tool the user
	// could never install must not take down the categories that work, so an
	// absent tool is not_applicable with a reason naming it.
	res := ToolNotInstalled("security", "semgrep", "install with pip")
	if res.Status != schema.StatusNotApplicable {
		t.Errorf("expected not_applicable, got %q", res.Status)
	}
	if !strings.Contains(res.Reason, "semgrep is not installed") {
		t.Errorf("reason must name the missing tool, got %q", res.Reason)
	}
	if !strings.Contains(res.Reason, "install with pip") {
		t.Errorf("reason must carry the install hint, got %q", res.Reason)
	}
}
