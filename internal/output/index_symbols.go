package output

import (
	"path/filepath"
	"sort"

	"github.com/rayyan-41/Tinkit/internal/adapters"
	"github.com/rayyan-41/Tinkit/internal/schema"
)

// hotspotTopN caps the emitted hotspot ranking at 20 entries, matching the
// churn ranking's existing fileChurnTopN. A full per-file listing would be
// the entire repository, which is not a hotspot list.
const hotspotTopN = 20

// BuildAndWriteSymbolIndex writes .tinkit/latest/index/by_symbol.json from
// the symbols the ctags adapter produced. It is called from
// BuildAndWriteIndex so the symbol index is built from the same in-memory
// results the other indexes use, not by re-running ctags or re-reading
// shard files.
func BuildAndWriteSymbolIndex(indexDir string, results map[string]*adapters.CategoryResult) error {
	r, ok := results["symbols"]
	if !ok || r == nil || len(r.Symbols) == 0 {
		// No symbols: write an empty index so the file always exists
		// when the category ran. A consumer that expects the file would
		// otherwise fail on a repo with no definitions (e.g. a pure
		// data directory).
		idx := schema.SymbolIndex{
			TinkitSchemaVersion: schema.TinkitSchemaVersion,
			Symbols:             []schema.SymbolEntry{},
		}
		return writeJSON(filepath.Join(indexDir, "by_symbol.json"), idx)
	}

	idx := schema.SymbolIndex{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		Symbols:             r.Symbols,
	}
	return writeJSON(filepath.Join(indexDir, "by_symbol.json"), idx)
}

// BuildAndWriteHotspots writes .tinkit/latest/index/hotspots.json by joining
// the git_history adapter's per-file churn ranking with per-file finding
// counts from the security, secrets, and platforms categories. Both
// component numbers already exist in the results; this function computes
// the join, not the inputs.
//
// This is a join, not a judgement (design doc §1): the two numbers are
// emitted alongside the path so a consumer can recompute the ordering.
// No risk score, no severity weighting, no label.
func BuildAndWriteHotspots(indexDir, repoPath string, results map[string]*adapters.CategoryResult) error {
	hotspots := computeHotspots(repoPath, results)

	if len(hotspots) == 0 {
		hotspots = []schema.HotspotEntry{}
	}

	idx := schema.HotspotIndex{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		Hotspots:            hotspots,
	}
	return writeJSON(filepath.Join(indexDir, "hotspots.json"), idx)
}

// computeHotspots joins churn data with finding density and returns the top
// hotspotTopN entries. The join is on file path: for each file in the churn
// ranking, count how many findings (security + secrets + platforms) name
// that file. Files with no findings get findings=0 and still appear if they
// have high churn, because the ranking is on churn first -- a consumer may
// want to know about heavily-changed files even when they are clean.
//
// Ties break on findings descending, then path ascending: two files with
// equal churn and equal findings must not order by map iteration (section
// 2.1).
func computeHotspots(repoPath string, results map[string]*adapters.CategoryResult) []schema.HotspotEntry {
	r, ok := results["git_history"]
	if !ok || r == nil || len(r.FileChurn) == 0 {
		return nil
	}

	// findingCounts accumulates per-file finding counts from the three
	// finding-bearing categories. It is a construction aid only.
	findingCounts := make(map[string]int)

	countFindings := func(findings []schema.Finding) {
		for _, f := range findings {
			findingCounts[f.File]++
		}
	}

	if sec, ok := results["security"]; ok {
		countFindings(sec.Findings)
	}
	if sec, ok := results["secrets"]; ok {
		countFindings(sec.Findings)
	}
	if sec, ok := results["platforms"]; ok {
		countFindings(sec.IaCFindings)
	}

	// Build the hotspot list from the churn ranking. The churn list is
	// already capped at fileChurnTopN (20) and sorted by commits desc,
	// path asc. We re-sort by our composite key: churn desc, findings
	// desc, path asc.
	entries := make([]schema.HotspotEntry, 0, len(r.FileChurn))
	// A churn path is only ranked if it resolves inside the scanned tree.
	// git reports paths relative to the repository root, which is not the
	// scanned directory when a subdirectory is scanned. Without this the
	// hotspot list for a fixture was twenty of Tinkit's own source files,
	// every one of them with findings: 0 -- a ranking of files that are not
	// in the tree being ranked. by_file.json had the same defect and the
	// same fix; see withinRepo in index.go.
	for _, fc := range r.FileChurn {
		if !withinRepo(repoPath, fc.Path) {
			continue
		}
		entries = append(entries, schema.HotspotEntry{
			Path:     fc.Path,
			Churn:    fc.Commits,
			Findings: findingCounts[fc.Path],
		})
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Churn != entries[j].Churn {
			return entries[i].Churn > entries[j].Churn
		}
		if entries[i].Findings != entries[j].Findings {
			return entries[i].Findings > entries[j].Findings
		}
		return entries[i].Path < entries[j].Path
	})

	if len(entries) > hotspotTopN {
		entries = entries[:hotspotTopN]
	}
	return entries
}
