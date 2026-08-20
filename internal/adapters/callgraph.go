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
	return ok && entry.Status.ShouldRun()
}

func (a *CallGraphAdapter) Run(ctx context.Context, repoPath string, opts RunOptions) (*CategoryResult, error) {
	if opts.FastMode() {
		return SkippedForMode("call_graph", opts.Mode), nil
	}

	// Extraction reads from_function/to_function metadata off each match, which
	// only purpose-written call-graph rules carry. The generic security ruleset
	// has none, so this stage used to run the whole SAST engine over the entire
	// repository a second time -- with the same arguments as the security stage
	// that had just finished -- and report succeeded_empty from it. That was the
	// single most expensive thing in a scan and it could not, even in principle,
	// produce an edge.
	if opts.CallGraphRules == "" {
		return &CategoryResult{
			Category: "call_graph",
			Status:   schema.StatusNotApplicable,
			Reason:   "no call-graph ruleset configured (set call_graph.rules in tinkit.config)",
		}, nil
	}

	if _, _, installed := lookupSemgrepEngine(opts); !installed {
		return ToolNotInstalled("call_graph", "opengrep", tools.InstallHint("opengrep")), nil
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
	bin, _, _ := lookupSemgrepEngine(opts)
	cmd := exec.CommandContext(ctx, bin, semgrepScanArgs(repoPath, opts, opts.CallGraphRules)...)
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
