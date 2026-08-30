package output

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/adapters"
	"github.com/rayyan-41/Tinkit/internal/schema"
)

// sameFileCap bounds same_file edges per file to prevent quadratic blowup.
// A file with N findings in different lines yields at most N*(N-1)/2 pairs;
// capping at 50 keeps the output proportionate even on files with 100+
// findings while still surfacing the most important cross-category edges
// (those with a same_line or endpoint connection are prioritised).
const sameFileCap = 50

// BuildAndWriteEdges computes co-location edges from the same in-memory
// results the shards and file index are built from, then writes
// edges.json under latestDir/index/. It does not re-read shard files
// and does not walk the repository again.
//
// Path 4 in §2.1: every tie must break on something stable. Edges sort
// by file, then line, then from.category, from.id, then to.id.
func BuildAndWriteEdges(latestDir string, results map[string]*adapters.CategoryResult) error {
	edges := computeEdges(results)
	index := schema.EdgeIndex{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		Edges:               edges,
	}
	return writeJSON(filepath.Join(latestDir, "index", "edges.json"), index)
}

// computeEdges builds all co-location edges from the raw category results.
// It collects records per file/line and per file, then emits same_line,
// in_endpoint_file, and same_file edges in priority order, capping
// same_file at sameFileCap per file.
func computeEdges(results map[string]*adapters.CategoryResult) []schema.Edge {
	// Collect all records (findings + endpoints) keyed by file. Endpoints
	// carry an extra line map so in_endpoint_file edges can locate the
	// endpoint's declaration.
	type fileData struct {
		records  []edgeFileRecord
		endptSet map[string]bool // method+path for dedup
	}
	files := make(map[string]*fileData)
	ensureFile := func(p string) *fileData {
		if d, ok := files[p]; ok {
			return d
		}
		d := &fileData{endptSet: make(map[string]bool)}
		files[p] = d
		return d
	}

	// endpointsByFile records, per file, the endpoint declarations with
	// their line numbers. Endpoints do not carry line numbers in the
	// schema, so this is built from the raw results and used only during
	// edge computation — it is never serialised.
	type endpointDecl struct {
		method string
		path   string
		line   int
	}
	endpointsByFile := make(map[string][]endpointDecl)

	if r, ok := results["security"]; ok {
		for _, f := range r.Findings {
			d := ensureFile(f.File)
			d.records = append(d.records, edgeFileRecord{
				category: "security", id: f.ID, line: f.LineStart,
			})
		}
	}
	if r, ok := results["secrets"]; ok {
		for _, f := range r.Findings {
			d := ensureFile(f.File)
			d.records = append(d.records, edgeFileRecord{
				category: "secrets", id: f.ID, line: f.LineStart,
			})
		}
	}
	if r, ok := results["platforms"]; ok {
		for _, f := range r.IaCFindings {
			d := ensureFile(f.File)
			d.records = append(d.records, edgeFileRecord{
				category: "platforms", id: f.ID, line: f.LineStart,
			})
		}
	}
	if r, ok := results["api"]; ok {
		for _, ep := range r.Endpoints {
			if ep.File == "" {
				continue
			}
			eid := endpointID(ep.Method, ep.Path, ep.File)
			d := ensureFile(ep.File)
			d.records = append(d.records, edgeFileRecord{
				category: "endpoints", id: eid, line: 0, isEndpt: true,
				method: ep.Method, path: ep.Path,
			})
			key := ep.Method + "\x00" + ep.Path
			if !d.endptSet[key] {
				d.endptSet[key] = true
				endpointsByFile[ep.File] = append(endpointsByFile[ep.File], endpointDecl{
					method: ep.Method, path: ep.Path,
				})
			}
		}
	}

	var allEdges []schema.Edge

	// Process each file: emit same_line, in_endpoint_file, then capped
	// same_file. File list is sorted for determinism (§2.1).
	filePaths := make([]string, 0, len(files))
	for p := range files {
		filePaths = append(filePaths, p)
	}
	sort.Strings(filePaths)

	for _, fp := range filePaths {
		d := files[fp]
		// Finding-only records: same_line and same_file only apply to
		// findings; endpoints are handled separately via in_endpoint_file.
		var findings []edgeFileRecord
		for _, r := range d.records {
			if !r.isEndpt {
				findings = append(findings, r)
			}
		}

		// same_line: group findings by line, pair across categories.
		byLine := make(map[int][]edgeFileRecord)
		for _, r := range findings {
			byLine[r.line] = append(byLine[r.line], r)
		}
		for _, recs := range byLine {
			for i := 0; i < len(recs); i++ {
				for j := i + 1; j < len(recs); j++ {
					a, b := orientEdge(recs[i].category, recs[i].id, recs[j].category, recs[j].id)
					allEdges = append(allEdges, schema.Edge{
						Relation: "same_line", File: fp, Line: recs[i].line,
						From: schema.EdgeEndpoint{Category: a.cat, ID: a.id},
						To:   schema.EdgeEndpoint{Category: b.cat, ID: b.id},
					})
				}
			}
		}

		// in_endpoint_file: findings to endpoints in the same file.
		// The endpoint's declaration line is not on the Endpoint struct,
		// so we look it up in the local endpointsByFile map. When no
		// line is available (the common case), the edge line is 0.
		for _, r := range findings {
			for _, ep := range endpointsByFile[fp] {
				eid := endpointID(ep.method, ep.path, fp)
				a, b := orientEdge(r.category, r.id, "endpoints", eid)
				allEdges = append(allEdges, schema.Edge{
					Relation: "in_endpoint_file", File: fp, Line: ep.line,
					From: schema.EdgeEndpoint{Category: a.cat, ID: a.id},
					To:   schema.EdgeEndpoint{Category: b.cat, ID: b.id},
				})
			}
		}

		// same_file: cross-category pairs at different lines. Capped at
		// sameFileCap per file, prioritising pairs that also have a
		// same_line or endpoint connection (those are most useful to a
		// consuming agent).
		if len(findings) < 2 {
			continue
		}
		crossPairs := collectSameFilePairs(findings)
		prioritiseSameFilePairs(crossPairs, d.endptSet, byLine)
		emit := crossPairs
		if len(emit) > sameFileCap {
			emit = emit[:sameFileCap]
		}
		for _, p := range emit {
			a, b := orientEdge(p.a.category, p.a.id, p.b.category, p.b.id)
			// Use the lower line number of the two records for the
			// edge's line field. This is a heuristic; the relation is
			// "same_file" not "same_line", so the exact line is less
			// important than the stable, deterministic value.
			line := p.a.line
			if p.b.line < line {
				line = p.b.line
			}
			allEdges = append(allEdges, schema.Edge{
				Relation: "same_file", File: fp, Line: line,
				From: schema.EdgeEndpoint{Category: a.cat, ID: a.id},
				To:   schema.EdgeEndpoint{Category: b.cat, ID: b.id},
			})
		}
	}

	// Global sort: file, line, from.category, from.id, to.id (§2.1).
	sortEdges(allEdges)
	// Return a non-nil empty slice so JSON marshalling emits [] rather
	// than null — an empty edges file is valid and expected for scans
	// with no cross-category co-location.
	if allEdges == nil {
		return []schema.Edge{}
	}
	return allEdges
}

// edgeFileRecord is one record (finding or endpoint) keyed by file during
// edge computation. It carries enough identity to locate the full record
// without inlining the whole finding.
type edgeFileRecord struct {
	category string
	id       string
	line     int
	isEndpt  bool
	method   string // endpoint method, only set when isEndpt
	path     string // endpoint path, only set when isEndpt
}

// edgePair is a same_file candidate: two records in different categories
// at different lines.
type edgePair struct {
	a, b edgeFileRecord
}

// collectSameFilePairs finds all cross-category pairs at different lines
// within a file. Pairs within the same category are excluded: every pair
// of findings in one category shares a file constantly, and emitting
// those would bury the useful edges in noise (D2-brief).
func collectSameFilePairs(records []edgeFileRecord) []edgePair {
	// Group by category for efficient cross-category pairing.
	byCat := make(map[string][]edgeFileRecord)
	for _, r := range records {
		byCat[r.category] = append(byCat[r.category], r)
	}
	cats := make([]string, 0, len(byCat))
	for c := range byCat {
		cats = append(cats, c)
	}
	sort.Strings(cats)

	var pairs []edgePair
	for i := 0; i < len(cats); i++ {
		for j := i + 1; j < len(cats); j++ {
			for _, a := range byCat[cats[i]] {
				for _, b := range byCat[cats[j]] {
					if a.line == b.line {
						continue // same_line already emitted
					}
					pairs = append(pairs, edgePair{a: a, b: b})
				}
			}
		}
	}
	return pairs
}

// prioritiseSameFilePairs reorders same_file pairs so those connected to
// a same_line pair or an endpoint come first, keeping the most useful
// edges under the cap. The sort is stable relative to the input order.
func prioritiseSameFilePairs(pairs []edgePair, endptSet map[string]bool, byLine map[int][]edgeFileRecord) {
	// Build a set of record IDs that appear on a multi-category line.
	sameLineIDs := make(map[string]bool)
	for _, recs := range byLine {
		if len(recs) < 2 {
			continue
		}
		cats := make(map[string]bool)
		for _, r := range recs {
			cats[r.category] = true
		}
		if len(cats) < 2 {
			continue
		}
		for _, r := range recs {
			sameLineIDs[r.id] = true
		}
	}

	// Endpoint-connected: a record whose file has an endpoint.
	hasEndpoint := len(endptSet) > 0

	sort.SliceStable(pairs, func(i, j int) bool {
		ri := scorePair(pairs[i], sameLineIDs, hasEndpoint)
		rj := scorePair(pairs[j], sameLineIDs, hasEndpoint)
		return ri > rj // higher score first
	})
}

// scorePair returns a priority score for a same_file pair. Same_line
// connection scores highest; endpoint connection scores next; plain
// cross-category scores lowest.
func scorePair(p edgePair, sameLineIDs map[string]bool, hasEndpoint bool) int {
	if sameLineIDs[p.a.id] || sameLineIDs[p.b.id] {
		return 2
	}
	if hasEndpoint {
		return 1
	}
	return 0
}

// endpointID derives a stable identifier for an endpoint from its method,
// path, and file. This mirrors the structure of schema.ComputeFindingID
// but uses endpoint-specific fields.
func endpointID(method, epPath, file string) string {
	input := strings.Join([]string{"endpoint", method, epPath, file}, "|")
	hash := sha256.Sum256([]byte(input))
	return fmt.Sprintf("sha256:%x", hash)
}

// edgeOrientation holds the stable from/to assignment for an edge. §2.1:
// pick a stable orientation (category then id, ascending) and never emit
// both directions.
type edgeOrientation struct {
	cat, id string
}

// orientEdge returns the stable from/to assignment for two records. The
// record with the smaller category name is "from"; on tie, the smaller
// id is "from". This is deterministic regardless of input order.
func orientEdge(catA, idA, catB, idB string) (from, to edgeOrientation) {
	if catA < catB || (catA == catB && idA < idB) {
		return edgeOrientation{cat: catA, id: idA}, edgeOrientation{cat: catB, id: idB}
	}
	return edgeOrientation{cat: catB, id: idB}, edgeOrientation{cat: catA, id: idA}
}

// sortEdges orders edges by file, then line, then from.category, from.id,
// then to.id. This is the canonical sort for §2.1 determinism.
func sortEdges(edges []schema.Edge) {
	sort.Slice(edges, func(i, j int) bool {
		ei, ej := edges[i], edges[j]
		if ei.File != ej.File {
			return ei.File < ej.File
		}
		if ei.Line != ej.Line {
			return ei.Line < ej.Line
		}
		if ei.From.Category != ej.From.Category {
			return ei.From.Category < ej.From.Category
		}
		if ei.From.ID != ej.From.ID {
			return ei.From.ID < ej.From.ID
		}
		return ei.To.ID < ej.To.ID
	})
}
