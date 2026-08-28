package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

func RunDiff(fromManifest, toManifest *schema.TinkitManifest, fromDir, toDir string) (*schema.TinkitDiff, error) {
	categories := make(map[string]schema.DiffCategory)
	totalNew, totalResolved, totalModified, totalUnchanged := 0, 0, 0, 0

	catNames := []string{"security", "secrets", "dependencies", "platforms", "database", "api", "call_graph", "git_history"}

	for _, cat := range catNames {
		fromCat, fromExists := fromManifest.Categories[cat]
		toCat, toExists := toManifest.Categories[cat]

		if !fromExists && !toExists {
			continue
		}

		dc, err := diffCategory(cat, fromCat, toCat, fromDir, toDir)
		if err != nil {
			return nil, fmt.Errorf("diffing category %s: %w", cat, err)
		}

		catNew := len(dc.New)
		catResolved := len(dc.Resolved)
		catModified := len(dc.Modified)

		totalNew += catNew
		totalResolved += catResolved
		totalModified += catModified

		for _, shard := range dc.Shards {
			totalNew += len(shard.New)
			totalResolved += len(shard.Resolved)
			totalModified += len(shard.Modified)
		}

		categories[cat] = dc
	}

	totalUnchanged = countTotalFindings(fromManifest) - totalResolved - totalModified

	return &schema.TinkitDiff{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		Compared: schema.DiffCompared{
			From: fmt.Sprintf("T%d_%s", fromManifest.Run.RunNumber, shortSHA(fromManifest.Run.CommitSHA)),
			To:   fmt.Sprintf("T%d_%s", toManifest.Run.RunNumber, shortSHA(toManifest.Run.CommitSHA)),
		},
		Summary: schema.DiffSummary{
			New:       totalNew,
			Resolved:  totalResolved,
			Modified:  totalModified,
			Unchanged: totalUnchanged,
		},
		Categories: categories,
	}, nil
}

func diffCategory(cat string, fromCat, toCat schema.CategoryInfo, fromDir, toDir string) (schema.DiffCategory, error) {
	if cat == "api" {
		return diffAPICategory(fromCat, toCat, fromDir, toDir)
	}

	fromFindings := loadCategoryFindings(cat, fromCat, fromDir)
	toFindings := loadCategoryFindings(cat, toCat, toDir)

	return diffFindings(fromFindings, toFindings), nil
}

func diffAPICategory(fromCat, toCat schema.CategoryInfo, fromDir, toDir string) (schema.DiffCategory, error) {
	dc := schema.DiffCategory{
		Shards: make(map[string]schema.DiffCategory),
	}

	allShardNames := make(map[string]bool)
	for _, s := range fromCat.Shards {
		allShardNames[s] = true
	}
	for _, s := range toCat.Shards {
		allShardNames[s] = true
	}

	if len(allShardNames) == 0 {
		fromEndpoints := loadAPIEndpoints(fromCat, fromDir)
		toEndpoints := loadAPIEndpoints(toCat, toDir)
		fromFindings := endpointsToFindings(fromEndpoints)
		toFindings := endpointsToFindings(toEndpoints)
		return diffFindings(fromFindings, toFindings), nil
	}

	for shardName := range allShardNames {
		fromShard := loadAPIShardFindings(shardName, fromDir)
		toShard := loadAPIShardFindings(shardName, toDir)
		shardDiff := diffFindings(fromShard, toShard)
		if len(shardDiff.New) > 0 || len(shardDiff.Resolved) > 0 || len(shardDiff.Modified) > 0 {
			dc.Shards[shardName] = shardDiff
		}
	}

	return dc, nil
}

func loadCategoryFindings(cat string, info schema.CategoryInfo, dir string) []schema.Finding {
	if info.Status == schema.StatusNotApplicable || info.Status == schema.StatusFailed {
		return nil
	}

	path := filepath.Join(dir, cat+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}

	// Not every category shard is a {findings: [...]} document. Decoding
	// git_history or call_graph as one yields an empty finding list and a
	// silently empty diff, which reads as "nothing changed" rather than as a
	// failure to read. Each shape gets its own decoder.
	switch cat {
	case "git_history":
		return commitsToFindings(data)
	case "call_graph":
		return callEdgesToFindings(data)
	}

	var shard schema.CategoryShard
	if err := json.Unmarshal(data, &shard); err != nil {
		return nil
	}

	return shard.Findings
}

// commitsToFindings projects a git_history shard onto the finding shape the
// diff engine compares. Identity is the commit SHA, which is already stable.
func commitsToFindings(data []byte) []schema.Finding {
	var shard schema.GitHistoryShard
	if err := json.Unmarshal(data, &shard); err != nil {
		return nil
	}

	findings := make([]schema.Finding, 0, len(shard.RecentCommits))
	for _, c := range shard.RecentCommits {
		findings = append(findings, schema.Finding{
			ID:         schema.ComputeFindingID("git_history", "git", c.SHA, "", c.SHA),
			SourceTool: "git",
			RuleID:     c.SHA,
			Message:    c.Message,
		})
	}
	return findings
}

// callEdgesToFindings projects a call_graph shard onto the finding shape. An
// edge's identity is the from/to pair, so an edge appearing or disappearing
// shows up as new or resolved.
func callEdgesToFindings(data []byte) []schema.Finding {
	var shard schema.CallGraphShard
	if err := json.Unmarshal(data, &shard); err != nil {
		return nil
	}

	findings := make([]schema.Finding, 0, len(shard.Edges))
	for _, e := range shard.Edges {
		findings = append(findings, schema.Finding{
			ID:         schema.ComputeFindingID("call_graph", "callgraph", e.From+"->"+e.To, e.From, e.To),
			SourceTool: "callgraph",
			RuleID:     e.From + " -> " + e.To,
			Message:    e.To,
		})
	}
	return findings
}

func loadAPIEndpoints(info schema.CategoryInfo, dir string) []schema.Endpoint {
	if info.Status == schema.StatusNotApplicable {
		return nil
	}

	var endpoints []schema.Endpoint
	for _, shardName := range info.Shards {
		path := filepath.Join(dir, "api", "shards", shardName+".json")
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}

		var shard schema.APIShard
		if err := json.Unmarshal(data, &shard); err != nil {
			continue
		}

		endpoints = append(endpoints, shard.Endpoints...)
	}

	return endpoints
}

func loadAPIShardFindings(shardName, dir string) []schema.Finding {
	path := filepath.Join(dir, "api", "shards", shardName+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}

	var shard schema.APIShard
	if err := json.Unmarshal(data, &shard); err != nil {
		return nil
	}

	return endpointsToFindings(shard.Endpoints)
}

func endpointsToFindings(endpoints []schema.Endpoint) []schema.Finding {
	findings := make([]schema.Finding, len(endpoints))
	for i, ep := range endpoints {
		findings[i] = schema.Finding{
			ID:         schema.ComputeFindingID("api", "endpoint", ep.Method+":"+ep.Path, ep.File, ep.Handler),
			SourceTool: "endpoint",
			RuleID:     ep.Method + " " + ep.Path,
			File:       ep.File,
			LineStart:  0,
			LineEnd:    0,
			Message:    ep.Handler,
		}
	}
	return findings
}

func diffFindings(fromFindings, toFindings []schema.Finding) schema.DiffCategory {
	fromMap := make(map[string]schema.Finding)
	for _, f := range fromFindings {
		fromMap[f.ID] = f
	}

	toMap := make(map[string]schema.Finding)
	for _, f := range toFindings {
		toMap[f.ID] = f
	}

	var dc schema.DiffCategory

	for id, toF := range toMap {
		if _, exists := fromMap[id]; !exists {
			dc.New = append(dc.New, toF)
		}
	}

	for id, fromF := range fromMap {
		if _, exists := toMap[id]; !exists {
			dc.Resolved = append(dc.Resolved, fromF)
		}
	}

	for id, toF := range toMap {
		if fromF, exists := fromMap[id]; exists {
			if findingChanged(fromF, toF) {
				dc.Modified = append(dc.Modified, schema.DiffModified{
					ID:     id,
					Before: fromF,
					After:  toF,
				})
			}
		}
	}

	sortFindings(dc.New)
	sortFindings(dc.Resolved)
	sort.Slice(dc.Modified, func(i, j int) bool {
		return dc.Modified[i].ID < dc.Modified[j].ID
	})

	return dc
}

func findingChanged(from, to schema.Finding) bool {
	return from.Severity != to.Severity ||
		from.File != to.File ||
		from.LineStart != to.LineStart ||
		from.Message != to.Message
}

func sortFindings(findings []schema.Finding) {
	sort.Slice(findings, func(i, j int) bool {
		if findings[i].File != findings[j].File {
			return findings[i].File < findings[j].File
		}
		return findings[i].LineStart < findings[j].LineStart
	})
}

// countTotalFindings sums every counter in the manifest. total_tables is
// already distinct (set by countTables during buildManifest), so summing it
// directly here is correct -- the dedup happens at write time, not at read time.
func countTotalFindings(m *schema.TinkitManifest) int {
	total := 0
	for _, cat := range m.Categories {
		total += cat.TotalFindings
		total += cat.TotalEndpoints
		total += cat.TotalEdges
		total += cat.TotalTables
		total += cat.TotalCommits
	}
	return total
}

func shortSHA(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

func LoadManifest(dir string) (*schema.TinkitManifest, error) {
	path := filepath.Join(dir, "tinkit.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading manifest: %w", err)
	}

	var manifest schema.TinkitManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("parsing manifest: %w", err)
	}

	return &manifest, nil
}

func LoadManifestFromRunDir(runsDir, dirName string) (*schema.TinkitManifest, error) {
	path := filepath.Join(runsDir, dirName, "tinkit.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading manifest from run %s: %w", dirName, err)
	}

	var manifest schema.TinkitManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("parsing manifest from run %s: %w", dirName, err)
	}

	return &manifest, nil
}

func ResolveRef(runsDir, ref string) (string, *schema.TinkitManifest, error) {
	if strings.HasPrefix(ref, "T") {
		return resolveRunNumber(runsDir, ref)
	}

	if _, err := os.Stat(filepath.Join(runsDir, ref)); err == nil {
		manifest, err := LoadManifestFromRunDir(runsDir, ref)
		if err != nil {
			return "", nil, err
		}
		return ref, manifest, nil
	}

	return resolveGitRef(runsDir, ref)
}

func resolveRunNumber(runsDir, ref string) (string, *schema.TinkitManifest, error) {
	var num int
	fmt.Sscanf(ref, "T%d", &num)

	entries, err := os.ReadDir(runsDir)
	if err != nil {
		return "", nil, fmt.Errorf("reading runs dir: %w", err)
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		_, runNum, _, err := parseRunDirName(entry.Name())
		if err != nil {
			continue
		}
		if runNum == num {
			manifest, err := LoadManifestFromRunDir(runsDir, entry.Name())
			if err != nil {
				return "", nil, err
			}
			return entry.Name(), manifest, nil
		}
	}

	return "", nil, fmt.Errorf("run T%d not found in %s", num, runsDir)
}

func resolveGitRef(runsDir, ref string) (string, *schema.TinkitManifest, error) {
	entries, err := os.ReadDir(runsDir)
	if err != nil {
		return "", nil, fmt.Errorf("reading runs dir: %w", err)
	}

	type candidate struct {
		name     string
		manifest *schema.TinkitManifest
	}

	var candidates []candidate
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		manifest, err := LoadManifestFromRunDir(runsDir, entry.Name())
		if err != nil {
			continue
		}
		if strings.HasPrefix(manifest.Run.CommitSHA, ref) {
			candidates = append(candidates, candidate{name: entry.Name(), manifest: manifest})
		}
	}

	if len(candidates) == 0 {
		return "", nil, fmt.Errorf("no run found matching git ref %q", ref)
	}

	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].manifest.Run.RunNumber > candidates[j].manifest.Run.RunNumber
	})

	return candidates[0].name, candidates[0].manifest, nil
}

func GetLatestRuns(runsDir string) (string, string, error) {
	entries, err := os.ReadDir(runsDir)
	if err != nil {
		return "", "", fmt.Errorf("reading runs dir: %w", err)
	}

	var dirs []string
	for _, entry := range entries {
		if entry.IsDir() {
			dirs = append(dirs, entry.Name())
		}
	}

	if len(dirs) < 2 {
		return "", "", fmt.Errorf("need at least 2 runs to diff, found %d", len(dirs))
	}

	sort.Strings(dirs)
	return dirs[len(dirs)-2], dirs[len(dirs)-1], nil
}

func parseRunDirName(dirName string) (string, int, string, error) {
	parts := strings.SplitN(dirName, "_T", 2)
	if len(parts) != 2 {
		return "", 0, "", fmt.Errorf("invalid run dir name: %s", dirName)
	}
	timestamp := parts[0]

	rest := parts[1]
	dashIdx := strings.Index(rest, "_")
	if dashIdx < 0 {
		return "", 0, "", fmt.Errorf("invalid run dir name: %s", dirName)
	}

	n := 0
	for _, c := range rest[:dashIdx] {
		if c < '0' || c > '9' {
			return "", 0, "", fmt.Errorf("invalid run number in: %s", dirName)
		}
		n = n*10 + int(c-'0')
	}

	sha := rest[dashIdx+1:]
	return timestamp, n, sha, nil
}
