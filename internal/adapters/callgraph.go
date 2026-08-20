package adapters

import (
	"context"
	"encoding/json"
	"os/exec"

	"github.com/rayyan-41/Tinkit/internal/schema"
	"github.com/rayyan-41/Tinkit/internal/tools"
)

type CallGraphAdapter struct{}

func NewCallGraphAdapter() *CallGraphAdapter {
	return &CallGraphAdapter{}
}

func (a *CallGraphAdapter) Name() string {
	return "callgraph-semgrep"
}

func (a *CallGraphAdapter) Category() string {
	return "call_graph"
}

func (a *CallGraphAdapter) IsApplicable(check *schema.TinkitCheck) bool {
	entry, ok := check.Applicability["call_graph"]
	return ok && entry.Status != schema.StatusNotApplicable
}

func (a *CallGraphAdapter) Run(ctx context.Context, repoPath string, opts RunOptions) (*CategoryResult, error) {
	if _, installed := opts.Lookup("semgrep"); !installed {
		return ToolNotInstalled("call_graph", "semgrep", tools.InstallHint("semgrep")), nil
	}

	edges, entryPoints, err := extractCallGraph(ctx, repoPath, opts)
	if err != nil {
		return &CategoryResult{
			Category: "call_graph",
			Status:   schema.StatusFailed,
			Reason:   commandFailureReason(err),
		}, nil
	}

	status := schema.StatusSucceededEmpty
	if len(edges) > 0 {
		status = schema.StatusSucceeded
	}

	return &CategoryResult{
		Category:    "call_graph",
		Status:      status,
		Edges:       edges,
		EntryPoints: entryPoints,
	}, nil
}

type semgrepCallResult struct {
	Results []struct {
		CheckID string `json:"check_id"`
		Path    string `json:"path"`
		Start   struct {
			Line int `json:"line"`
		} `json:"start"`
		Extra struct {
			Metadata struct {
				FromFunction string `json:"from_function"`
				ToFunction   string `json:"to_function"`
			} `json:"metadata"`
		} `json:"extra"`
	} `json:"results"`
}

func extractCallGraph(ctx context.Context, repoPath string, opts RunOptions) ([]schema.CallEdge, []string, error) {
	args := []string{"scan", "--json", "--config", "auto", "--quiet", "--metrics=off"}
	for _, excl := range opts.ExcludePatterns {
		args = append(args, "--exclude", excl)
	}
	args = append(args, repoPath)

	cmd := exec.CommandContext(ctx, opts.Tool("semgrep"), args...)
	output, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			_ = exitErr
			return nil, nil, nil
		}
		return nil, nil, err
	}

	var result semgrepCallResult
	if err := json.Unmarshal(output, &result); err != nil {
		return nil, nil, err
	}

	edgeSet := make(map[string]bool)
	entryPointSet := make(map[string]bool)
	var edges []schema.CallEdge
	var entryPoints []string

	for _, r := range result.Results {
		from := r.Extra.Metadata.FromFunction
		to := r.Extra.Metadata.ToFunction

		if from == "" || to == "" {
			continue
		}

		key := from + "->" + to
		if !edgeSet[key] {
			edgeSet[key] = true
			edges = append(edges, schema.CallEdge{
				From: from,
				To:   to,
			})
		}

		entryPointSet[from] = true
	}

	for ep := range entryPointSet {
		entryPoints = append(entryPoints, ep)
	}

	return edges, entryPoints, nil
}
