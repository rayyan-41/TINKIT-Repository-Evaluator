package adapters

import (
	"context"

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
