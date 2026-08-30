package output

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/adapters"
	"github.com/rayyan-41/Tinkit/internal/schema"
)

// TestComputeEdges_SameLine verifies that two records on one line yield
// exactly one same_line edge, not two (D2-brief).
func TestComputeEdges_SameLine(t *testing.T) {
	results := map[string]*adapters.CategoryResult{
		"security": {
			Category: "security",
			Findings: []schema.Finding{
				{ID: "sec_a", File: "auth/routes.py", LineStart: 30},
			},
		},
		"secrets": {
			Category: "secrets",
			Findings: []schema.Finding{
				{ID: "sec_b", File: "auth/routes.py", LineStart: 30},
			},
		},
	}
	edges := computeEdges(results)
	if len(edges) != 1 {
		t.Fatalf("expected 1 edge, got %d", len(edges))
	}
	e := edges[0]
	if e.Relation != "same_line" {
		t.Errorf("relation = %q, want same_line", e.Relation)
	}
	if e.File != "auth/routes.py" {
		t.Errorf("file = %q, want auth/routes.py", e.File)
	}
	if e.Line != 30 {
		t.Errorf("line = %d, want 30", e.Line)
	}
	// Stable orientation: secrets < security alphabetically.
	if e.From.Category != "secrets" || e.To.Category != "security" {
		t.Errorf("orientation = %s->%s, want secrets->security", e.From.Category, e.To.Category)
	}
}

// TestComputeEdges_SameFile_NoIntraCategory verifies that two findings
// in the same category in the same file yield no same_file edge
// (D2-brief: "every pair of findings inside one category shares a file
// constantly").
func TestComputeEdges_SameFile_NoIntraCategory(t *testing.T) {
	results := map[string]*adapters.CategoryResult{
		"security": {
			Category: "security",
			Findings: []schema.Finding{
				{ID: "a", File: "app.py", LineStart: 10},
				{ID: "b", File: "app.py", LineStart: 20},
				{ID: "c", File: "app.py", LineStart: 30},
			},
		},
	}
	edges := computeEdges(results)
	if len(edges) != 0 {
		t.Fatalf("expected 0 edges, got %d", len(edges))
	}
}

// TestComputeEdges_NoSelfLink verifies that a record never links to
// itself (D2-brief).
func TestComputeEdges_NoSelfLink(t *testing.T) {
	results := map[string]*adapters.CategoryResult{
		"security": {
			Category: "security",
			Findings: []schema.Finding{
				{ID: "only_one", File: "app.py", LineStart: 10},
			},
		},
	}
	edges := computeEdges(results)
	for _, e := range edges {
		if e.From.ID == e.To.ID && e.From.Category == e.To.Category {
			t.Errorf("self-link: %+v", e)
		}
	}
}

// TestComputeEdges_OrderStable verifies that ordering is stable
// regardless of the order results are supplied in (D2-brief). Go map
// iteration is randomised; running computeEdges multiple times with
// the same data exercises the sort.
func TestComputeEdges_OrderStable(t *testing.T) {
	base := map[string]*adapters.CategoryResult{
		"security": {
			Category: "security",
			Findings: []schema.Finding{
				{ID: "zzz", File: "z.py", LineStart: 5},
				{ID: "aaa", File: "a.py", LineStart: 5},
				{ID: "mid", File: "m.py", LineStart: 5},
			},
		},
		"secrets": {
			Category: "secrets",
			Findings: []schema.Finding{
				{ID: "sec_z", File: "z.py", LineStart: 5},
				{ID: "sec_a", File: "a.py", LineStart: 5},
				{ID: "sec_m", File: "m.py", LineStart: 5},
			},
		},
	}
	// Rebuild a fresh map each iteration to randomise insertion order.
	for i := 0; i < 20; i++ {
		fresh := make(map[string]*adapters.CategoryResult)
		for k, v := range base {
			fresh[k] = v
		}
		edges := computeEdges(fresh)
		if len(edges) != 3 {
			t.Fatalf("iteration %d: expected 3 edges, got %d", i, len(edges))
		}
		// Edges must be sorted: a.py, m.py, z.py.
		if edges[0].File != "a.py" {
			t.Errorf("iteration %d: first file = %q, want a.py", i, edges[0].File)
		}
		if edges[1].File != "m.py" {
			t.Errorf("iteration %d: second file = %q, want m.py", i, edges[1].File)
		}
		if edges[2].File != "z.py" {
			t.Errorf("iteration %d: third file = %q, want z.py", i, edges[2].File)
		}
		// Stable orientation within each edge.
		for _, e := range edges {
			if e.From.Category != "secrets" {
				t.Errorf("iteration %d: from category = %q, want secrets", i, e.From.Category)
			}
		}
	}
}

// TestComputeEdges_EmptyScan verifies that an empty scan produces a
// valid, empty edges file rather than null (D2-brief).
func TestComputeEdges_EmptyScan(t *testing.T) {
	edges := computeEdges(map[string]*adapters.CategoryResult{})
	if edges == nil {
		t.Fatal("edges is nil; want non-nil empty slice")
	}
	if len(edges) != 0 {
		t.Errorf("expected 0 edges, got %d", len(edges))
	}
}

// TestComputeEdges_SameFileCap verifies that the cap on same_file edges
// per file actually holds under a synthetic file with many findings
// (D2-brief).
func TestComputeEdges_SameFileCap(t *testing.T) {
	// 20 findings in security + 20 in secrets on different lines in the
	// same file: 400 same_file pairs. The cap should hold.
	findingsSec := make([]schema.Finding, 20)
	findingsSecrets := make([]schema.Finding, 20)
	for i := 0; i < 20; i++ {
		findingsSec[i] = schema.Finding{
			ID: "sec_" + string(rune('a'+i)), File: "big.py", LineStart: i * 100,
		}
		findingsSecrets[i] = schema.Finding{
			ID: "sct_" + string(rune('a'+i)), File: "big.py", LineStart: i*100 + 50,
		}
	}
	results := map[string]*adapters.CategoryResult{
		"security": {Category: "security", Findings: findingsSec},
		"secrets":  {Category: "secrets", Findings: findingsSecrets},
	}
	edges := computeEdges(results)

	sameFileCount := 0
	for _, e := range edges {
		if e.Relation == "same_file" {
			sameFileCount++
		}
	}
	if sameFileCount > sameFileCap {
		t.Errorf("same_file edges = %d, want <= %d", sameFileCount, sameFileCap)
	}
	if sameFileCount == 0 {
		t.Error("expected some same_file edges")
	}
}

// TestComputeEdges_InEndpointFile verifies that a finding in a file
// that declares an endpoint produces an in_endpoint_file edge
// (D2-brief).
func TestComputeEdges_InEndpointFile(t *testing.T) {
	results := map[string]*adapters.CategoryResult{
		"security": {
			Category: "security",
			Findings: []schema.Finding{
				{ID: "find1", File: "routes.py", LineStart: 10},
			},
		},
		"api": {
			Category: "api",
			Endpoints: []schema.Endpoint{
				{Method: "GET", Path: "/items", File: "routes.py"},
			},
		},
	}
	edges := computeEdges(results)
	if len(edges) != 1 {
		t.Fatalf("expected 1 edge, got %d", len(edges))
	}
	e := edges[0]
	if e.Relation != "in_endpoint_file" {
		t.Errorf("relation = %q, want in_endpoint_file", e.Relation)
	}
	// Finding is "security", endpoint is "endpoints". "endpoints" <
	// "security" alphabetically, so endpoint is from.
	if e.From.Category != "endpoints" || e.To.Category != "security" {
		t.Errorf("orientation = %s->%s, want endpoints->security",
			e.From.Category, e.To.Category)
	}
}

// TestComputeEdges_CrossCategorySameFile verifies that two findings in
// different categories at different lines produce a same_file edge.
func TestComputeEdges_CrossCategorySameFile(t *testing.T) {
	results := map[string]*adapters.CategoryResult{
		"security": {
			Category: "security",
			Findings: []schema.Finding{
				{ID: "s1", File: "app.py", LineStart: 10},
			},
		},
		"secrets": {
			Category: "secrets",
			Findings: []schema.Finding{
				{ID: "c1", File: "app.py", LineStart: 20},
			},
		},
	}
	edges := computeEdges(results)
	if len(edges) != 1 {
		t.Fatalf("expected 1 edge, got %d", len(edges))
	}
	if edges[0].Relation != "same_file" {
		t.Errorf("relation = %q, want same_file", edges[0].Relation)
	}
}

// TestComputeEdges_EndpointIDStable verifies that the synthetic
// endpoint ID is deterministic across calls.
func TestComputeEdges_EndpointIDStable(t *testing.T) {
	id1 := endpointID("GET", "/items", "routes.py")
	id2 := endpointID("GET", "/items", "routes.py")
	if id1 != id2 {
		t.Errorf("endpoint IDs differ: %q vs %q", id1, id2)
	}
	id3 := endpointID("POST", "/items", "routes.py")
	if id1 == id3 {
		t.Errorf("different endpoints produced same ID: %q", id1)
	}
}

// TestBuildAndWriteEdges_Integration verifies that the full write path
// produces valid JSON that round-trips correctly.
func TestBuildAndWriteEdges_Integration(t *testing.T) {
	dir := t.TempDir()
	latestDir := filepath.Join(dir, ".tinkit", "latest")

	results := map[string]*adapters.CategoryResult{
		"security": {
			Category: "security",
			Findings: []schema.Finding{
				{ID: "f1", File: "auth/routes.py", LineStart: 30, Severity: "high"},
			},
		},
		"secrets": {
			Category: "secrets",
			Findings: []schema.Finding{
				{ID: "f2", File: "auth/routes.py", LineStart: 30},
			},
		},
	}
	if err := BuildAndWriteEdges(latestDir, results); err != nil {
		t.Fatalf("BuildAndWriteEdges: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(latestDir, "index", "edges.json"))
	if err != nil {
		t.Fatalf("read edges.json: %v", err)
	}
	var index schema.EdgeIndex
	if err := json.Unmarshal(data, &index); err != nil {
		t.Fatalf("unmarshal edges.json: %v", err)
	}
	if index.TinkitSchemaVersion != schema.TinkitSchemaVersion {
		t.Errorf("schema version = %q, want %q", index.TinkitSchemaVersion, schema.TinkitSchemaVersion)
	}
	if len(index.Edges) != 1 {
		t.Fatalf("edges = %d, want 1", len(index.Edges))
	}
	if index.Edges[0].Relation != "same_line" {
		t.Errorf("relation = %q, want same_line", index.Edges[0].Relation)
	}
}

// TestBuildAndWriteEdges_EmptyProducesValidJSON verifies that an empty
// scan writes edges.json with an empty array, not null.
func TestBuildAndWriteEdges_EmptyProducesValidJSON(t *testing.T) {
	dir := t.TempDir()
	latestDir := filepath.Join(dir, ".tinkit", "latest")

	if err := BuildAndWriteEdges(latestDir, map[string]*adapters.CategoryResult{}); err != nil {
		t.Fatalf("BuildAndWriteEdges: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(latestDir, "index", "edges.json"))
	if err != nil {
		t.Fatalf("read edges.json: %v", err)
	}
	var index schema.EdgeIndex
	if err := json.Unmarshal(data, &index); err != nil {
		t.Fatalf("unmarshal edges.json: %v", err)
	}
	if index.Edges == nil {
		t.Error("edges is nil; want non-nil empty array")
	}
	if len(index.Edges) != 0 {
		t.Errorf("expected 0 edges, got %d", len(index.Edges))
	}
}
