package adapters

import (
	"context"
	"os"
	"path/filepath"
	"runtime"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

type Adapter interface {
	Name() string
	Category() string
	IsApplicable(check *schema.TinkitCheck) bool
	Run(ctx context.Context, repoPath string, opts RunOptions) (*CategoryResult, error)
}

type RunOptions struct {
	ExcludePatterns []string
	// BinDir is the tool cache `tinkit init` populates (.tinkit/bin). Adapters
	// resolve their tool through it before falling back to PATH.
	BinDir string
}

// Tool resolves the executable to invoke for a tool name.
//
// Every adapter used to shell out to the bare name, so the .tinkit/bin cache
// that init fills was never consulted: init and the adapters were two halves
// of a feature that had never been connected. A pinned binary in the cache now
// wins over whatever happens to be on PATH, which is also what the section 9
// determinism guarantee requires -- otherwise the lockfile describes one
// version while the scan silently runs another.
//
// PATH remains the fallback, so tools the user installed themselves (semgrep
// via pip, joern, codeql) still work.
func (o RunOptions) Tool(name string) string {
	if o.BinDir == "" {
		return name
	}

	candidate := filepath.Join(o.BinDir, name)
	if runtime.GOOS == "windows" {
		candidate += ".exe"
	}

	if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
		return candidate
	}
	return name
}

type CategoryResult struct {
	Category    string
	Status      schema.Status
	Reason      string
	Findings    []schema.Finding
	Endpoints   []schema.Endpoint
	Edges       []schema.CallEdge
	Commits     []schema.Commit
	Packages    []schema.Package
	Platforms   []string
	IaCFindings []schema.Finding
	Schemas     []schema.TableSchema
	EntryPoints []string
}
