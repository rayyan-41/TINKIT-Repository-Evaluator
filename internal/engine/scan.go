package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/rayyan-41/Tinkit/internal/adapters"
	"github.com/rayyan-41/Tinkit/internal/config"
	"github.com/rayyan-41/Tinkit/internal/output"
	"github.com/rayyan-41/Tinkit/internal/pathfilter"
	"github.com/rayyan-41/Tinkit/internal/schema"
	"github.com/rayyan-41/Tinkit/internal/tools"
)

type ScanResult struct {
	Manifest  *schema.TinkitManifest
	LatestDir string
}

func RunScan(repoPath string, check *schema.TinkitCheck, lock *config.TinkitLock, cfg *config.TinkitConfig) (*ScanResult, error) {
	started := time.Now()

	absPath, err := filepath.Abs(repoPath)
	if err != nil {
		return nil, fmt.Errorf("resolving path: %w", err)
	}

	registry := adapters.NewRegistry([]adapters.Adapter{
		adapters.NewGitAdapter(),
		adapters.NewTruffleHogAdapter(),
		adapters.NewOSVScannerAdapter(),
		adapters.NewSemgrepAdapter(),
		adapters.NewCheckovAdapter(),
		adapters.NewORMIntrospectAdapter(),
		adapters.NewAPIExtractAdapter(),
		adapters.NewCallGraphAdapter(),
		adapters.NewCtagsAdapter(),
	})

	ctx := context.Background()

	// Each stage fans out to an external process that is itself parallel and
	// memory-hungry (semgrep, checkov, osv-scanner). Running one per CPU
	// core would exhaust memory on a 64-core CI runner and contend for I/O
	// on a laptop. Capping at NumCPU/2 keeps the machine responsive while
	// still overlapping I/O-bound stages; the floor of 1 prevents a
	// single-core VM from stalling entirely.
	maxParallel := autoConcurrency()
	if cfg.Concurrency.MaxParallelStages != "auto" {
		fmt.Sscanf(cfg.Concurrency.MaxParallelStages, "%d", &maxParallel)
	}

	opts := adapters.RunOptions{
		ExcludePatterns: pathfilter.EffectiveExcludes(cfg.Exclude),
		StageTimeout:    time.Duration(cfg.Timeouts.PerStageSeconds) * time.Second,
		SecurityRules:   cfg.Security.Rules,
		CallGraphRules:  cfg.CallGraph.Rules,
		Mode:            cfg.Mode,
		BinDir:          tools.GetBinDir(absPath),
		ToolVersions:    lockedToolVersions(lock),
	}

	results, err := registry.RunAll(ctx, check, absPath, opts, maxParallel)
	if err != nil {
		return nil, fmt.Errorf("running adapters: %w", err)
	}

	for _, result := range results {
		if result.Status == schema.StatusFailed {
			return nil, &ScanStageError{
				Category: result.Category,
				Reason:   result.Reason,
			}
		}
	}

	tinkitDir := filepath.Join(absPath, ".tinkit")
	latestDir := filepath.Join(tinkitDir, "latest")

	// Allocate the run number once and thread it through both the manifest and
	// the archive directory name. These must agree: `tinkit diff T4` matches the
	// run number parsed from the directory name but reports it from the manifest,
	// so two independent reads of the counter put every archived run off by one.
	runNumber, err := output.NextRunNumber(tinkitDir)
	if err != nil {
		return nil, fmt.Errorf("allocating run number: %w", err)
	}

	if err := os.RemoveAll(latestDir); err != nil {
		return nil, fmt.Errorf("cleaning latest dir: %w", err)
	}
	if err := os.MkdirAll(latestDir, 0755); err != nil {
		return nil, fmt.Errorf("creating latest dir: %w", err)
	}

	// §6.4/§7.4: the grouping strategy is selected once per run, from the
	// structural classification `check` produced, and the same result feeds the
	// manifest, the JSON shards, and the Markdown projection. Recomputing it per
	// writer risks the three disagreeing.
	grouped := groupAPIResults(results, check)

	manifest, err := buildManifest(absPath, check, cfg, results, lock, runNumber, grouped, time.Since(started))
	if err != nil {
		return nil, fmt.Errorf("building manifest: %w", err)
	}

	if err := writeCategoryShards(latestDir, results, grouped); err != nil {
		return nil, fmt.Errorf("writing shards: %w", err)
	}

	// §14 / C1: build the inverted index from the same in-memory results
	// the shards are built from, so a consuming agent can ask "what touches
	// this file?" without opening every shard and joining on path.
	if err := output.BuildAndWriteIndex(latestDir, absPath, results); err != nil {
		return nil, fmt.Errorf("writing index: %w", err)
	}

	if err := output.WriteManifest(absPath, manifest); err != nil {
		return nil, fmt.Errorf("writing manifest: %w", err)
	}

	if err := writeMarkdownProjections(absPath, latestDir, results, manifest, grouped); err != nil {
		return nil, fmt.Errorf("writing markdown: %w", err)
	}

	archiveDir := filepath.Join(tinkitDir, "runs")
	timestamp := time.Now().UTC().Format("2006-01-02T15-04-05Z")
	sha := check.Repo.CommitSHA
	if len(sha) > 7 {
		sha = sha[:7]
	}

	if err := output.ArchiveRun(archiveDir, timestamp, runNumber, sha, manifest, latestDir); err != nil {
		return nil, fmt.Errorf("archiving run: %w", err)
	}

	return &ScanResult{
		Manifest:  manifest,
		LatestDir: latestDir,
	}, nil
}

// groupAPIResults runs the §6.4 strategy-selection chain over the API
// category, if one was produced. Returns nil when there is no API result.
func groupAPIResults(results map[string]*adapters.CategoryResult, check *schema.TinkitCheck) *GroupedResult {
	apiResult, ok := results["api"]
	if !ok || apiResult == nil {
		return nil
	}
	return SelectAPIGrouping(apiResult.Endpoints, check.CodeOrganization)
}

type ScanStageError struct {
	Category string
	Reason   string
}

func (e *ScanStageError) Error() string {
	return fmt.Sprintf("stage %s failed: %s", e.Category, e.Reason)
}

func buildManifest(repoPath string, check *schema.TinkitCheck, cfg *config.TinkitConfig, results map[string]*adapters.CategoryResult, lock *config.TinkitLock, runNumber int, grouped *GroupedResult, elapsed time.Duration) (*schema.TinkitManifest, error) {
	categories := make(map[string]schema.CategoryInfo)

	for cat, result := range results {
		info := schema.CategoryInfo{
			Status:     result.Status,
			Path:       fmt.Sprintf(".tinkit/latest/%s.json", cat),
			Reason:     result.Reason,
			DurationMS: result.Duration.Milliseconds(),
			Coverage:   result.Coverage,
		}

		switch cat {
		case "security", "secrets", "platforms":
			info.TotalFindings = len(result.Findings) + len(result.IaCFindings)
		case "dependencies":
			// total_findings counted packages, so a scan surfacing 43
			// vulnerabilities across 6 packages reported "6 findings".
			for _, pkg := range result.Packages {
				info.TotalFindings += len(pkg.Vulnerabilities)
			}
			info.TotalPackages = len(result.Packages)
		case "database":
			info.TotalTables = countTables(result.Schemas)
		case "api":
			info.TotalEndpoints = len(result.Endpoints)
			// §6.2: the api category is described by an index plus a shard
			// list, not by a single file. It previously carried
			// path=".tinkit/latest/api.json", which never exists -- any agent
			// navigating the manifest was pointed at a missing file.
			if grouped != nil && grouped.Index != nil {
				info.Path = ""
				info.Index = ".tinkit/latest/api/_index.json"
				info.GroupedBy = grouped.Index.GroupedBy
				info.GroupingConfidence = grouped.Index.GroupingConfidence
				info.Shards = make([]string, 0, len(grouped.Index.Shards))
				for _, s := range grouped.Index.Shards {
					info.Shards = append(info.Shards, s.Name)
				}
			}
		case "call_graph":
			info.TotalEdges = len(result.Edges)
		case "git_history":
			info.TotalCommits = len(result.Commits)
		case "symbols":
			// The symbols category writes to the index rather than to a
			// per-category shard. Pointing Path at the index file keeps the
			// manifest's promise that a category names where to read it:
			// clearing it left a consumer told symbols succeeded with no way
			// to find them.
			info.Path = ".tinkit/latest/index/by_symbol.json"
		}

		// When a non-API category exceeds defaultShardSize records it is
		// sharded into <cat>/_index.json plus <cat>/shards/*.json. The
		// manifest must point at the index rather than a single file, and
		// name every shard so a consumer can discover them without listing
		// the directory. The threshold check mirrors writeCategoryShards
		// exactly -- both functions see the same record count, so they
		// agree on whether to shard.
		if cat != "api" && categoryRecordCount(cat, result) > defaultShardSize {
			info.Path = ""
			info.Index = fmt.Sprintf(".tinkit/latest/%s/_index.json", cat)
			info.Shards = categoryShardNames(cat, result)
		}

		categories[cat] = info
	}

	// A category that never ran still belongs in the manifest. Omitting it left
	// a reader unable to distinguish "Tinkit does not cover this" from "this
	// repo has no such surface" from "the stage is switched off" -- and an
	// agent reading tinkit.json had no way to know the category exists at all.
	// Section 2.2 wants those states distinguishable, not absent.
	for _, cat := range schema.AllCategories {
		if _, ran := categories[cat]; ran {
			continue
		}
		categories[cat] = schema.CategoryInfo{
			Status: schema.StatusNotApplicable,
			Reason: notApplicableReason(check, cat),
		}
	}

	toolVersions := make(map[string]schema.ToolVersion)
	if lock != nil {
		for name, entry := range lock.Tools {
			toolVersions[name] = schema.ToolVersion{
				BinaryVersion:  entry.BinaryVersion,
				DatasetVersion: entry.DatasetVersion,
				Enabled:        entry.Enabled,
			}
		}
	}

	// An adapter that ran successfully may report a dataset identity the
	// lockfile does not know about -- the security adapter computes a
	// ruleset digest at scan time, because the ruleset is not a binary
	// the lockfile pins. Merging here lets the manifest carry that
	// identity alongside the lockfile's binary version without requiring
	// the lockfile to predict it.
	//
	// The key is the adapter's DatasetTool, not its category. Keying by
	// category invented a tool_versions entry named "security" with an
	// empty binary_version while the real opengrep entry carried no
	// ruleset identity -- the section 2.1 provenance record read
	// backwards. The categories are visited in sorted order because map
	// iteration in an emission path is how this project has already
	// broken byte-identical output once.
	datasetCats := make([]string, 0, len(results))
	for cat := range results {
		datasetCats = append(datasetCats, cat)
	}
	sort.Strings(datasetCats)
	for _, cat := range datasetCats {
		result := results[cat]
		if result.DatasetVersion == "" || result.DatasetTool == "" {
			continue
		}
		tv := toolVersions[result.DatasetTool]
		tv.DatasetVersion = result.DatasetVersion
		toolVersions[result.DatasetTool] = tv
	}

	// The summary collects values the run already produced — size from
	// check.Stats, counts from the per-category totals above, and severity
	// totals by iterating Finding.Severity on the finding-bearing categories.
	// Nothing is re-derived: a summary that disagrees with the categories it
	// summarises is worse than no summary.
	summary := buildSummary(check, results, categories)

	manifest := &schema.TinkitManifest{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		Run: schema.RunInfo{
			RunNumber:    runNumber,
			Timestamp:    time.Now().UTC().Format(time.RFC3339),
			DurationSecs: int(elapsed.Round(time.Second).Seconds()),
			CommitSHA:    check.Repo.CommitSHA,
			Branch:       check.Repo.Branch,
			Mode:         cfg.Mode,
		},
		ToolVersions: toolVersions,
		Categories:   categories,
		Index:        &schema.IndexInfo{Path: ".tinkit/latest/index"},
		Summary:      summary,
	}

	return manifest, nil
}

// buildSummary collects the repository overview from output the run already
// produced: size from check.Stats, counts from the category totals that
// buildManifest just computed, and severity buckets by iterating
// Finding.Severity across the finding-bearing categories (security, secrets,
// platforms IaC, dependencies). Nothing is re-derived from raw tool output —
// the summary must agree with the categories it summarises.
func buildSummary(check *schema.TinkitCheck, results map[string]*adapters.CategoryResult, categories map[string]schema.CategoryInfo) *schema.Summary {
	// Languages sorted by name for deterministic output (§2.1).
	langs := make([]schema.LanguageSummary, len(check.Stats.Languages))
	for i, l := range check.Stats.Languages {
		langs[i] = schema.LanguageSummary{Name: l.Name, Files: l.FileCount, LOC: l.LOC}
	}
	sort.Slice(langs, func(i, j int) bool { return langs[i].Name < langs[j].Name })

	// A finding whose tool states no severity buckets as "unknown", not as
	// the empty string. TruffleHog does not grade secrets, so the first
	// version of this emitted a findings_by_severity key of "" -- output a
	// consumer has to special-case to read at all. "unknown" is the
	// spelling the rest of the codebase already uses; see semgrepSeverity
	// in internal/adapters/semgrep.go, which maps the empty case the same
	// way and explains why the bands exist.
	bySeverity := make(map[string]int)
	bucket := func(sev string) {
		if sev == "" {
			sev = "unknown"
		}
		bySeverity[sev]++
	}

	for cat, result := range results {
		switch cat {
		case "security", "secrets":
			for _, f := range result.Findings {
				bucket(f.Severity)
			}
		case "platforms":
			for _, f := range result.IaCFindings {
				bucket(f.Severity)
			}
		case "dependencies":
			for _, pkg := range result.Packages {
				for _, v := range pkg.Vulnerabilities {
					bucket(v.Severity)
				}
			}
		}
	}

	totalFindings := 0
	for _, n := range bySeverity {
		totalFindings += n
	}

	return &schema.Summary{
		TotalFiles:     check.Stats.TotalFiles,
		TotalLOC:       check.Stats.TotalLOC,
		Languages:      langs,
		Organization:   string(check.CodeOrganization.Style),
		BySeverity:     bySeverity,
		TotalFindings:  totalFindings,
		TotalPackages:  categories["dependencies"].TotalPackages,
		TotalEndpoints: categories["api"].TotalEndpoints,
		TotalTables:    categories["database"].TotalTables,
		TotalCommits:   categories["git_history"].TotalCommits,
	}
}

// countTables returns the number of distinct table names across all sources.
// A Django/SQLAlchemy/Rails repo that also ships db/structure.sql or a Postgres
// init script declares the same logical table twice; summing
// len(s.Tables) over every source double-counts those overlaps and inflates
// the total_tables figure the manifest and diff both rely on.
func countTables(schemas []schema.TableSchema) int {
	seen := make(map[string]bool, 16)
	for _, s := range schemas {
		for _, t := range s.Tables {
			seen[t.Name] = true
		}
	}
	return len(seen)
}

func writeCategoryShards(latestDir string, results map[string]*adapters.CategoryResult, grouped *GroupedResult) error {
	for cat, result := range results {
		switch cat {
		case "security", "secrets":
			if err := writeFindingCategory(latestDir, cat, result); err != nil {
				return err
			}

		case "dependencies":
			if err := writeDependenciesCategory(latestDir, result); err != nil {
				return err
			}

		case "platforms":
			if err := writePlatformsCategory(latestDir, result); err != nil {
				return err
			}

		case "database":
			if err := writeDatabaseCategory(latestDir, result); err != nil {
				return err
			}

		case "call_graph":
			if err := writeCallGraphCategory(latestDir, result); err != nil {
				return err
			}

		case "git_history":
			if err := writeGitHistoryCategory(latestDir, result); err != nil {
				return err
			}

		case "api":
			if grouped == nil {
				continue
			}
			if err := output.WriteAPIShards(latestDir, grouped.Index, grouped.Shards); err != nil {
				return err
			}
		}
	}

	return nil
}

// writeFindingCategory writes security or secrets. When the finding count
// exceeds defaultShardSize the category is sharded into <cat>/_index.json
// plus <cat>/shards/*.json; otherwise it writes a single <cat>.json as
// before. Findings are sorted by ID before sharding so that two scans of
// the same repository produce byte-identical shards (section 2.1).
func writeFindingCategory(latestDir, cat string, result *adapters.CategoryResult) error {
	findings := result.Findings
	if len(findings) <= defaultShardSize {
		shard := &schema.CategoryShard{
			TinkitSchemaVersion: schema.TinkitSchemaVersion,
			Category:            cat,
			Status:              result.Status,
			Reason:              result.Reason,
			Findings:            findings,
		}
		return output.WriteCategoryShard(latestDir, cat, shard)
	}

	sort.Slice(findings, func(i, j int) bool {
		return findings[i].ID < findings[j].ID
	})

	pages := paginateFindings(findings)
	index := &schema.CategoryIndex{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		Category:            cat,
		TotalRecords:        len(findings),
	}
	shards := make(map[string]interface{}, len(pages))

	for i, page := range pages {
		name := fmt.Sprintf("shard-%04d", i+1)
		index.Shards = append(index.Shards, schema.CategoryShardRef{
			Name:  name,
			Count: len(page),
			Path:  fmt.Sprintf("shards/%s.json", name),
		})
		shards[name] = &schema.CategoryShard{
			TinkitSchemaVersion: schema.TinkitSchemaVersion,
			Category:            cat,
			Status:              result.Status,
			Reason:              result.Reason,
			Findings:            page,
		}
	}

	return output.WriteCategoryIndexShards(latestDir, cat, index, shards)
}

// writeDependenciesCategory shards packages when they exceed
// defaultShardSize. Packages are sorted by Name+Version+Ecosystem for
// deterministic shard boundaries.
func writeDependenciesCategory(latestDir string, result *adapters.CategoryResult) error {
	packages := result.Packages
	if len(packages) <= defaultShardSize {
		shard := &schema.DependenciesShard{
			TinkitSchemaVersion: schema.TinkitSchemaVersion,
			Category:            "dependencies",
			Status:              result.Status,
			Reason:              result.Reason,
			Packages:            packages,
		}
		return output.WriteDependenciesShard(latestDir, shard)
	}

	sort.Slice(packages, func(i, j int) bool {
		if packages[i].Name != packages[j].Name {
			return packages[i].Name < packages[j].Name
		}
		if packages[i].Version != packages[j].Version {
			return packages[i].Version < packages[j].Version
		}
		return packages[i].Ecosystem < packages[j].Ecosystem
	})

	pages := paginatePackages(packages)
	index := &schema.CategoryIndex{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		Category:            "dependencies",
		TotalRecords:        len(packages),
	}
	shards := make(map[string]interface{}, len(pages))

	for i, page := range pages {
		name := fmt.Sprintf("shard-%04d", i+1)
		index.Shards = append(index.Shards, schema.CategoryShardRef{
			Name:  name,
			Count: len(page),
			Path:  fmt.Sprintf("shards/%s.json", name),
		})
		shards[name] = &schema.DependenciesShard{
			TinkitSchemaVersion: schema.TinkitSchemaVersion,
			Category:            "dependencies",
			Status:              result.Status,
			Reason:              result.Reason,
			Packages:            page,
		}
	}

	return output.WriteCategoryIndexShards(latestDir, "dependencies", index, shards)
}

// writePlatformsCategory shards IaC findings when they exceed
// defaultShardSize. DetectedPlatforms is metadata carried in every shard
// so each shard is self-contained. Findings are sorted by ID.
func writePlatformsCategory(latestDir string, result *adapters.CategoryResult) error {
	findings := result.IaCFindings
	if len(findings) <= defaultShardSize {
		shard := &schema.PlatformsShard{
			TinkitSchemaVersion: schema.TinkitSchemaVersion,
			Category:            "platforms",
			Status:              result.Status,
			Reason:              result.Reason,
			DetectedPlatforms:   result.Platforms,
			IaCFindings:         findings,
			Coverage:            result.Coverage,
		}
		return output.WritePlatformsShard(latestDir, shard)
	}

	sort.Slice(findings, func(i, j int) bool {
		return findings[i].ID < findings[j].ID
	})

	pages := paginateFindings(findings)
	index := &schema.CategoryIndex{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		Category:            "platforms",
		TotalRecords:        len(findings),
	}
	shards := make(map[string]interface{}, len(pages))

	for i, page := range pages {
		name := fmt.Sprintf("shard-%04d", i+1)
		index.Shards = append(index.Shards, schema.CategoryShardRef{
			Name:  name,
			Count: len(page),
			Path:  fmt.Sprintf("shards/%s.json", name),
		})
		shards[name] = &schema.PlatformsShard{
			TinkitSchemaVersion: schema.TinkitSchemaVersion,
			Category:            "platforms",
			Status:              result.Status,
			Reason:              result.Reason,
			DetectedPlatforms:   result.Platforms,
			IaCFindings:         page,
			Coverage:            result.Coverage,
		}
	}

	return output.WriteCategoryIndexShards(latestDir, "platforms", index, shards)
}

// writeDatabaseCategory shards schemas when they exceed defaultShardSize.
// Schemas are sorted by Source for deterministic boundaries.
func writeDatabaseCategory(latestDir string, result *adapters.CategoryResult) error {
	schemas := result.Schemas
	if len(schemas) <= defaultShardSize {
		shard := &schema.DatabaseShard{
			TinkitSchemaVersion: schema.TinkitSchemaVersion,
			Category:            "database",
			Status:              result.Status,
			Reason:              result.Reason,
			Schemas:             schemas,
		}
		return output.WriteDatabaseShard(latestDir, shard)
	}

	sort.Slice(schemas, func(i, j int) bool {
		return schemas[i].Source < schemas[j].Source
	})

	pages := paginateSchemas(schemas)
	index := &schema.CategoryIndex{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		Category:            "database",
		TotalRecords:        len(schemas),
	}
	shards := make(map[string]interface{}, len(pages))

	for i, page := range pages {
		name := fmt.Sprintf("shard-%04d", i+1)
		index.Shards = append(index.Shards, schema.CategoryShardRef{
			Name:  name,
			Count: len(page),
			Path:  fmt.Sprintf("shards/%s.json", name),
		})
		shards[name] = &schema.DatabaseShard{
			TinkitSchemaVersion: schema.TinkitSchemaVersion,
			Category:            "database",
			Status:              result.Status,
			Reason:              result.Reason,
			Schemas:             page,
		}
	}

	return output.WriteCategoryIndexShards(latestDir, "database", index, shards)
}

// writeCallGraphCategory shards edges when they exceed defaultShardSize.
// EntryPoints is metadata carried in every shard. Edges are sorted by
// From+To for deterministic boundaries.
func writeCallGraphCategory(latestDir string, result *adapters.CategoryResult) error {
	edges := result.Edges
	if len(edges) <= defaultShardSize {
		shard := &schema.CallGraphShard{
			TinkitSchemaVersion: schema.TinkitSchemaVersion,
			Category:            "call_graph",
			Status:              result.Status,
			Reason:              result.Reason,
			EntryPoints:         result.EntryPoints,
			Edges:               edges,
		}
		return output.WriteCallGraphShard(latestDir, shard)
	}

	sort.Slice(edges, func(i, j int) bool {
		if edges[i].From != edges[j].From {
			return edges[i].From < edges[j].From
		}
		return edges[i].To < edges[j].To
	})

	pages := paginateEdges(edges)
	index := &schema.CategoryIndex{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		Category:            "call_graph",
		TotalRecords:        len(edges),
	}
	shards := make(map[string]interface{}, len(pages))

	for i, page := range pages {
		name := fmt.Sprintf("shard-%04d", i+1)
		index.Shards = append(index.Shards, schema.CategoryShardRef{
			Name:  name,
			Count: len(page),
			Path:  fmt.Sprintf("shards/%s.json", name),
		})
		shards[name] = &schema.CallGraphShard{
			TinkitSchemaVersion: schema.TinkitSchemaVersion,
			Category:            "call_graph",
			Status:              result.Status,
			Reason:              result.Reason,
			EntryPoints:         result.EntryPoints,
			Edges:               page,
		}
	}

	return output.WriteCategoryIndexShards(latestDir, "call_graph", index, shards)
}

// writeGitHistoryCategory shards commits when they exceed defaultShardSize.
// Commits are sorted by SHA for deterministic boundaries. FileChurn is
// omitted from shards because it is derived from the full commit set and
// recomputing it per shard would produce a different ranking.
func writeGitHistoryCategory(latestDir string, result *adapters.CategoryResult) error {
	commits := result.Commits
	if len(commits) <= defaultShardSize {
		shard := &schema.GitHistoryShard{
			TinkitSchemaVersion: schema.TinkitSchemaVersion,
			Category:            "git_history",
			Status:              result.Status,
			Reason:              result.Reason,
			RecentCommits:       commits,
			FileChurn:           result.FileChurn,
		}
		return output.WriteGitHistoryShard(latestDir, shard)
	}

	sort.Slice(commits, func(i, j int) bool {
		return commits[i].SHA < commits[j].SHA
	})

	pages := paginateCommits(commits)
	index := &schema.CategoryIndex{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		Category:            "git_history",
		TotalRecords:        len(commits),
	}
	shards := make(map[string]interface{}, len(pages))

	for i, page := range pages {
		name := fmt.Sprintf("shard-%04d", i+1)
		index.Shards = append(index.Shards, schema.CategoryShardRef{
			Name:  name,
			Count: len(page),
			Path:  fmt.Sprintf("shards/%s.json", name),
		})
		shards[name] = &schema.GitHistoryShard{
			TinkitSchemaVersion: schema.TinkitSchemaVersion,
			Category:            "git_history",
			Status:              result.Status,
			Reason:              result.Reason,
			RecentCommits:       page,
		}
	}

	return output.WriteCategoryIndexShards(latestDir, "git_history", index, shards)
}

// paginateFindings splits findings into pages of defaultShardSize.
func paginateFindings(findings []schema.Finding) [][]schema.Finding {
	var pages [][]schema.Finding
	for i := 0; i < len(findings); i += defaultShardSize {
		end := i + defaultShardSize
		if end > len(findings) {
			end = len(findings)
		}
		pages = append(pages, findings[i:end])
	}
	return pages
}

// paginatePackages splits packages into pages of defaultShardSize.
func paginatePackages(packages []schema.Package) [][]schema.Package {
	var pages [][]schema.Package
	for i := 0; i < len(packages); i += defaultShardSize {
		end := i + defaultShardSize
		if end > len(packages) {
			end = len(packages)
		}
		pages = append(pages, packages[i:end])
	}
	return pages
}

// paginateSchemas splits schemas into pages of defaultShardSize.
func paginateSchemas(schemas []schema.TableSchema) [][]schema.TableSchema {
	var pages [][]schema.TableSchema
	for i := 0; i < len(schemas); i += defaultShardSize {
		end := i + defaultShardSize
		if end > len(schemas) {
			end = len(schemas)
		}
		pages = append(pages, schemas[i:end])
	}
	return pages
}

// paginateEdges splits edges into pages of defaultShardSize.
func paginateEdges(edges []schema.CallEdge) [][]schema.CallEdge {
	var pages [][]schema.CallEdge
	for i := 0; i < len(edges); i += defaultShardSize {
		end := i + defaultShardSize
		if end > len(edges) {
			end = len(edges)
		}
		pages = append(pages, edges[i:end])
	}
	return pages
}

// paginateCommits splits commits into pages of defaultShardSize.
func paginateCommits(commits []schema.Commit) [][]schema.Commit {
	var pages [][]schema.Commit
	for i := 0; i < len(commits); i += defaultShardSize {
		end := i + defaultShardSize
		if end > len(commits) {
			end = len(commits)
		}
		pages = append(pages, commits[i:end])
	}
	return pages
}

func writeMarkdownProjections(repoPath, latestDir string, results map[string]*adapters.CategoryResult, manifest *schema.TinkitManifest, grouped *GroupedResult) error {
	manifestMd := output.RenderManifestMarkdown(manifest)
	if err := os.WriteFile(filepath.Join(repoPath, "tinkit.md"), []byte(manifestMd), 0644); err != nil {
		return err
	}

	for cat, result := range results {
		switch cat {
		case "security", "secrets":
			if categoryRecordCount(cat, result) > defaultShardSize {
				if err := writeShardedCategoryMarkdown(latestDir, cat, result); err != nil {
					return err
				}
			} else {
				shard := &schema.CategoryShard{
					Category: cat,
					Status:   result.Status,
					Findings: result.Findings,
				}
				md := output.RenderCategoryMarkdown(shard)
				if err := os.WriteFile(filepath.Join(latestDir, cat+".md"), []byte(md), 0644); err != nil {
					return err
				}
			}

		case "dependencies":
			if categoryRecordCount(cat, result) > defaultShardSize {
				if err := writeShardedCategoryMarkdown(latestDir, cat, result); err != nil {
					return err
				}
			} else {
				shard := &schema.DependenciesShard{
					Category: cat,
					Status:   result.Status,
					Packages: result.Packages,
				}
				md := output.RenderDependenciesMarkdown(shard)
				if err := os.WriteFile(filepath.Join(latestDir, cat+".md"), []byte(md), 0644); err != nil {
					return err
				}
			}

		case "platforms":
			if categoryRecordCount(cat, result) > defaultShardSize {
				if err := writeShardedCategoryMarkdown(latestDir, cat, result); err != nil {
					return err
				}
			} else {
				shard := &schema.PlatformsShard{
					Category:          cat,
					Status:            result.Status,
					DetectedPlatforms: result.Platforms,
					IaCFindings:       result.IaCFindings,
					Coverage:          result.Coverage,
				}
				md := output.RenderPlatformsMarkdown(shard)
				if err := os.WriteFile(filepath.Join(latestDir, cat+".md"), []byte(md), 0644); err != nil {
					return err
				}
			}

		case "database":
			if categoryRecordCount(cat, result) > defaultShardSize {
				if err := writeShardedCategoryMarkdown(latestDir, cat, result); err != nil {
					return err
				}
			} else {
				shard := &schema.DatabaseShard{
					Category: cat,
					Status:   result.Status,
					Schemas:  result.Schemas,
				}
				md := output.RenderDatabaseMarkdown(shard)
				if err := os.WriteFile(filepath.Join(latestDir, cat+".md"), []byte(md), 0644); err != nil {
					return err
				}
			}

		case "call_graph":
			if categoryRecordCount(cat, result) > defaultShardSize {
				if err := writeShardedCategoryMarkdown(latestDir, cat, result); err != nil {
					return err
				}
			} else {
				shard := &schema.CallGraphShard{
					Category:    cat,
					Status:      result.Status,
					EntryPoints: result.EntryPoints,
					Edges:       result.Edges,
				}
				md := output.RenderCallGraphMarkdown(shard)
				if err := os.WriteFile(filepath.Join(latestDir, cat+".md"), []byte(md), 0644); err != nil {
					return err
				}
			}

		case "git_history":
			if categoryRecordCount(cat, result) > defaultShardSize {
				if err := writeShardedCategoryMarkdown(latestDir, cat, result); err != nil {
					return err
				}
			} else {
				shard := &schema.GitHistoryShard{
					Category:      cat,
					Status:        result.Status,
					RecentCommits: result.Commits,
				}
				md := output.RenderGitHistoryMarkdown(shard)
				if err := os.WriteFile(filepath.Join(latestDir, cat+".md"), []byte(md), 0644); err != nil {
					return err
				}
			}

		case "api":
			if grouped == nil {
				continue
			}
			apiDir := filepath.Join(latestDir, "api")
			os.MkdirAll(filepath.Join(apiDir, "shards"), 0755)

			indexMd := output.RenderAPIIndexMarkdown(grouped.Index)
			if err := os.WriteFile(filepath.Join(apiDir, "_index.md"), []byte(indexMd), 0644); err != nil {
				return err
			}

			for name, shard := range grouped.Shards {
				md := output.RenderAPIShardMarkdown(shard)
				if err := os.WriteFile(filepath.Join(apiDir, "shards", name+".md"), []byte(md), 0644); err != nil {
					return err
				}
			}
		}
	}

	return nil
}

// writeShardedCategoryMarkdown writes the index and shard markdown files for
// a sharded category. The index lists every shard with its record count, and
// each shard file contains a subset of the records. The markdown is a pure
// projection of the JSON (section 2.4): nothing appears here that is not
// derivable from the sharded JSON files.
func writeShardedCategoryMarkdown(latestDir, cat string, result *adapters.CategoryResult) error {
	catDir := filepath.Join(latestDir, cat)
	shardsDir := filepath.Join(catDir, "shards")

	if err := os.MkdirAll(shardsDir, 0755); err != nil {
		return fmt.Errorf("creating %s markdown shards dir: %w", cat, err)
	}

	// Build the index markdown. The index mirrors the JSON index exactly:
	// same shard names, same counts, same order.
	count := categoryRecordCount(cat, result)
	numPages := (count + defaultShardSize - 1) / defaultShardSize

	var indexMd strings.Builder
	indexMd.WriteString(fmt.Sprintf("# %s Index\n\n", strings.Title(cat)))
	indexMd.WriteString(fmt.Sprintf("**Total records:** %d\n\n", count))
	indexMd.WriteString("| Shard | Count | Link |\n")
	indexMd.WriteString("|-------|-------|------|\n")

	for i := 0; i < numPages; i++ {
		name := fmt.Sprintf("shard-%04d", i+1)
		pageStart := i * defaultShardSize
		pageEnd := pageStart + defaultShardSize
		if pageEnd > count {
			pageEnd = count
		}
		pageCount := pageEnd - pageStart
		indexMd.WriteString(fmt.Sprintf("| %s | %d | [%s](shards/%s.md) |\n", name, pageCount, name, name))
	}

	if err := os.WriteFile(filepath.Join(catDir, "_index.md"), []byte(indexMd.String()), 0644); err != nil {
		return err
	}

	// Write each shard's markdown. The records are sorted the same way
	// writeCategoryShards sorts them, so the shard boundaries agree.
	switch cat {
	case "security", "secrets":
		findings := make([]schema.Finding, len(result.Findings))
		copy(findings, result.Findings)
		sort.Slice(findings, func(i, j int) bool {
			return findings[i].ID < findings[j].ID
		})
		for i := 0; i < numPages; i++ {
			name := fmt.Sprintf("shard-%04d", i+1)
			pageStart := i * defaultShardSize
			pageEnd := pageStart + defaultShardSize
			if pageEnd > len(findings) {
				pageEnd = len(findings)
			}
			shard := &schema.CategoryShard{
				Category: cat,
				Status:   result.Status,
				Findings: findings[pageStart:pageEnd],
			}
			md := output.RenderCategoryMarkdown(shard)
			if err := os.WriteFile(filepath.Join(shardsDir, name+".md"), []byte(md), 0644); err != nil {
				return err
			}
		}

	case "dependencies":
		packages := make([]schema.Package, len(result.Packages))
		copy(packages, result.Packages)
		sort.Slice(packages, func(i, j int) bool {
			if packages[i].Name != packages[j].Name {
				return packages[i].Name < packages[j].Name
			}
			if packages[i].Version != packages[j].Version {
				return packages[i].Version < packages[j].Version
			}
			return packages[i].Ecosystem < packages[j].Ecosystem
		})
		for i := 0; i < numPages; i++ {
			name := fmt.Sprintf("shard-%04d", i+1)
			pageStart := i * defaultShardSize
			pageEnd := pageStart + defaultShardSize
			if pageEnd > len(packages) {
				pageEnd = len(packages)
			}
			shard := &schema.DependenciesShard{
				Category: cat,
				Status:   result.Status,
				Packages: packages[pageStart:pageEnd],
			}
			md := output.RenderDependenciesMarkdown(shard)
			if err := os.WriteFile(filepath.Join(shardsDir, name+".md"), []byte(md), 0644); err != nil {
				return err
			}
		}

	case "platforms":
		findings := make([]schema.Finding, len(result.IaCFindings))
		copy(findings, result.IaCFindings)
		sort.Slice(findings, func(i, j int) bool {
			return findings[i].ID < findings[j].ID
		})
		for i := 0; i < numPages; i++ {
			name := fmt.Sprintf("shard-%04d", i+1)
			pageStart := i * defaultShardSize
			pageEnd := pageStart + defaultShardSize
			if pageEnd > len(findings) {
				pageEnd = len(findings)
			}
			shard := &schema.PlatformsShard{
				Category:          cat,
				Status:            result.Status,
				DetectedPlatforms: result.Platforms,
				IaCFindings:       findings[pageStart:pageEnd],
				Coverage:          result.Coverage,
			}
			md := output.RenderPlatformsMarkdown(shard)
			if err := os.WriteFile(filepath.Join(shardsDir, name+".md"), []byte(md), 0644); err != nil {
				return err
			}
		}

	case "database":
		schemas := make([]schema.TableSchema, len(result.Schemas))
		copy(schemas, result.Schemas)
		sort.Slice(schemas, func(i, j int) bool {
			return schemas[i].Source < schemas[j].Source
		})
		for i := 0; i < numPages; i++ {
			name := fmt.Sprintf("shard-%04d", i+1)
			pageStart := i * defaultShardSize
			pageEnd := pageStart + defaultShardSize
			if pageEnd > len(schemas) {
				pageEnd = len(schemas)
			}
			shard := &schema.DatabaseShard{
				Category: cat,
				Status:   result.Status,
				Schemas:  schemas[pageStart:pageEnd],
			}
			md := output.RenderDatabaseMarkdown(shard)
			if err := os.WriteFile(filepath.Join(shardsDir, name+".md"), []byte(md), 0644); err != nil {
				return err
			}
		}

	case "call_graph":
		edges := make([]schema.CallEdge, len(result.Edges))
		copy(edges, result.Edges)
		sort.Slice(edges, func(i, j int) bool {
			if edges[i].From != edges[j].From {
				return edges[i].From < edges[j].From
			}
			return edges[i].To < edges[j].To
		})
		for i := 0; i < numPages; i++ {
			name := fmt.Sprintf("shard-%04d", i+1)
			pageStart := i * defaultShardSize
			pageEnd := pageStart + defaultShardSize
			if pageEnd > len(edges) {
				pageEnd = len(edges)
			}
			shard := &schema.CallGraphShard{
				Category:    cat,
				Status:      result.Status,
				EntryPoints: result.EntryPoints,
				Edges:       edges[pageStart:pageEnd],
			}
			md := output.RenderCallGraphMarkdown(shard)
			if err := os.WriteFile(filepath.Join(shardsDir, name+".md"), []byte(md), 0644); err != nil {
				return err
			}
		}

	case "git_history":
		commits := make([]schema.Commit, len(result.Commits))
		copy(commits, result.Commits)
		sort.Slice(commits, func(i, j int) bool {
			return commits[i].SHA < commits[j].SHA
		})
		for i := 0; i < numPages; i++ {
			name := fmt.Sprintf("shard-%04d", i+1)
			pageStart := i * defaultShardSize
			pageEnd := pageStart + defaultShardSize
			if pageEnd > len(commits) {
				pageEnd = len(commits)
			}
			shard := &schema.GitHistoryShard{
				Category:      cat,
				Status:        result.Status,
				RecentCommits: commits[pageStart:pageEnd],
			}
			md := output.RenderGitHistoryMarkdown(shard)
			if err := os.WriteFile(filepath.Join(shardsDir, name+".md"), []byte(md), 0644); err != nil {
				return err
			}
		}
	}

	return nil
}

// applicabilityKeyFor maps a manifest category onto the key the check's
// applicability table uses for it. The two vocabularies differ: the check
// speaks of "sca" and "db", the manifest of "dependencies" and "database".
var applicabilityKeyFor = map[string]string{
	"dependencies": "sca",
	"database":     "db",
}

// notApplicableReason recovers why a category was never scanned, so the
// manifest carries the check's own explanation rather than a bare status.
func notApplicableReason(check *schema.TinkitCheck, category string) string {
	key := category
	if mapped, ok := applicabilityKeyFor[category]; ok {
		key = mapped
	}
	if entry, ok := check.Applicability[key]; ok && entry.Reason != "" {
		return entry.Reason
	}
	return "not applicable to this repository"
}

// lockedToolVersions is the binary version of each installed tool, so an
// adapter can name the exact build in a reason string without paying to
// probe it.
func lockedToolVersions(lock *config.TinkitLock) map[string]string {
	if lock == nil {
		return nil
	}
	out := make(map[string]string, len(lock.Tools))
	for name, entry := range lock.Tools {
		out[name] = entry.BinaryVersion
	}
	return out
}

// categoryRecordCount returns the number of records that determine whether
// a category is sharded. The count must match what writeCategoryShards uses
// to decide: findings for security/secrets, packages for dependencies, IaC
// findings for platforms, schemas for database, edges for call_graph, and
// commits for git_history.
func categoryRecordCount(cat string, result *adapters.CategoryResult) int {
	switch cat {
	case "security", "secrets":
		return len(result.Findings)
	case "dependencies":
		return len(result.Packages)
	case "platforms":
		return len(result.IaCFindings)
	case "database":
		return len(result.Schemas)
	case "call_graph":
		return len(result.Edges)
	case "git_history":
		return len(result.Commits)
	default:
		return 0
	}
}

// categoryShardNames returns the shard names that writeCategoryShards will
// produce for a sharded category. The names are deterministic: shard-0001,
// shard-0002, etc., matching the pagination logic exactly.
func categoryShardNames(cat string, result *adapters.CategoryResult) []string {
	count := categoryRecordCount(cat, result)
	if count <= defaultShardSize {
		return nil
	}
	numPages := (count + defaultShardSize - 1) / defaultShardSize
	names := make([]string, numPages)
	for i := 0; i < numPages; i++ {
		names[i] = fmt.Sprintf("shard-%04d", i+1)
	}
	return names
}

// autoConcurrency derives the default parallelism from the available CPUs.
//
// Each scan stage spawns an external process that is itself parallel and
// memory-hungry, so one stage per core would exhaust memory on a many-core
// machine. Halving the CPU count overlaps the I/O-bound stages without
// overwhelming the box.
//
// The floor is 4, not 1, because 4 is what this returned unconditionally
// before it looked at the machine at all. A floor of 1 meant a 4-core laptop
// -- the commonest machine this runs on -- dropped from four concurrent
// stages to two, so a change made to use more of a large machine would have
// quietly halved throughput on a small one. Stages spend nearly all their
// time waiting on a subprocess, so four in flight was never the constraint.
//
// No ceiling is needed: there are nine categories, so the stage count caps
// this on its own.
func autoConcurrency() int {
	n := runtime.NumCPU() / 2
	if n < 4 {
		n = 4
	}
	return n
}
