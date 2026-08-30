package output

import (
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/adapters"
	"github.com/rayyan-41/Tinkit/internal/schema"
)

// BuildAndWriteIndex constructs the inverted index from the same in-memory
// results the shards are built from, then writes by_file.json and
// by_module.json under latestDir/index/. It does not re-read the shard files
// and does not walk the repository again -- the brief forbids both.
//
// Paths in the results are already normalised by the adapters. This function
// does not re-normalise them: pathfilter.Slash / pathfilter.Relative are the
// only permitted helpers on tool output, and the paths have already been
// through them.
func BuildAndWriteIndex(latestDir, repoPath string, results map[string]*adapters.CategoryResult) error {
	fileEntries := buildFileEntries(repoPath, results)
	if len(fileEntries) == 0 {
		fileEntries = []schema.FileEntry{}
	}

	moduleEntries := buildModuleEntries(fileEntries)
	if len(moduleEntries) == 0 {
		moduleEntries = []schema.ModuleEntry{}
	}

	fileIndex := schema.FileIndex{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		Files:               fileEntries,
	}

	moduleIndex := schema.ModuleIndex{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		Modules:             moduleEntries,
	}

	indexDir := filepath.Join(latestDir, "index")
	if err := writeJSON(filepath.Join(indexDir, "by_file.json"), fileIndex); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(indexDir, "by_module.json"), moduleIndex); err != nil {
		return err
	}

	// Co-location edges: records that share a file, line, or endpoint.
	if err := BuildAndWriteEdges(latestDir, results); err != nil {
		return err
	}

	// Symbol index: definitions from universal-ctags. Called here rather
	// than from scan.go so every index file is built from the same
	// in-memory results in one place.
	if err := BuildAndWriteSymbolIndex(indexDir, results); err != nil {
		return err
	}

	// Hotspot index: churn joined with finding density. Same rationale
	// -- built from the same results, in the same function.
	if err := BuildAndWriteHotspots(indexDir, repoPath, results); err != nil {
		return err
	}

	return nil
}

// buildFileEntries collects every file path mentioned across all categories and
// assembles a sorted []FileEntry. The map is a construction aid only; it is
// never iterated in an emission path -- keys are collected, sorted, and emitted
// from the sorted slice, as section 2.1 requires.
func buildFileEntries(repoPath string, results map[string]*adapters.CategoryResult) []schema.FileEntry {
	// fileMap accumulates per-category records keyed by path. It is a
	// construction aid only; emission happens from a sorted slice.
	fileMap := make(map[string]*schema.FileEntry)

	ensureEntry := func(p string) *schema.FileEntry {
		if e, ok := fileMap[p]; ok {
			return e
		}
		e := &schema.FileEntry{Path: p}
		fileMap[p] = e
		return e
	}

	// security: findings carry File, RuleID, LineStart, Severity, ID.
	if r, ok := results["security"]; ok {
		for _, f := range r.Findings {
			e := ensureEntry(f.File)
			e.Security = append(e.Security, schema.FindingRef{
				ID:        f.ID,
				RuleID:    f.RuleID,
				LineStart: f.LineStart,
				Severity:  f.Severity,
			})
		}
	}

	// secrets: same Finding shape as security.
	if r, ok := results["secrets"]; ok {
		for _, f := range r.Findings {
			e := ensureEntry(f.File)
			e.Secrets = append(e.Secrets, schema.FindingRef{
				ID:        f.ID,
				RuleID:    f.RuleID,
				LineStart: f.LineStart,
				Severity:  f.Severity,
			})
		}
	}

	// platforms: IaCFindings carry the same Finding shape.
	if r, ok := results["platforms"]; ok {
		for _, f := range r.IaCFindings {
			e := ensureEntry(f.File)
			e.Platforms = append(e.Platforms, schema.FindingRef{
				ID:        f.ID,
				RuleID:    f.RuleID,
				LineStart: f.LineStart,
				Severity:  f.Severity,
			})
		}
	}

	// api: endpoints carry File, Method, Path, Handler.
	if r, ok := results["api"]; ok {
		for _, ep := range r.Endpoints {
			if ep.File == "" {
				continue
			}
			e := ensureEntry(ep.File)
			e.Endpoints = append(e.Endpoints, schema.EndpointRef{
				Method:  ep.Method,
				Path:    ep.Path,
				Handler: ep.Handler,
			})
		}
	}

	// database: schemas carry Source (a file path) and Tables. The index
	// records which tables a source file declares, not the full schema --
	// the shard has that detail.
	if r, ok := results["database"]; ok {
		for _, s := range r.Schemas {
			if s.Source == "" {
				continue
			}
			e := ensureEntry(s.Source)
			for _, t := range s.Tables {
				e.Tables = append(e.Tables, t.Name)
			}
		}
	}

	// git_history: FileChurn carries per-file commit counts. A commit
	// touches many files; the churn entry is already the per-file count,
	// so it is recorded directly rather than re-derived.
	//
	// A churn path is only indexed if it resolves inside the scanned tree.
	// git reports paths relative to the repository root, which is not the
	// scanned directory when a subdirectory is scanned -- and scanning one
	// of this project's own fixtures does exactly that. Without the check,
	// by_file.json listed twenty of Tinkit's own source files as entries in
	// a fixture's index: paths that do not exist in the tree the index
	// describes, which makes every lookup against it suspect.
	if r, ok := results["git_history"]; ok {
		for _, fc := range r.FileChurn {
			if !withinRepo(repoPath, fc.Path) {
				continue
			}
			e := ensureEntry(fc.Path)
			e.Commits = fc.Commits
		}
	}

	// Collect keys, sort, and emit from the sorted slice. Map iteration
	// order is nondeterministic; emitting from an unsorted map is how this
	// project has already broken byte-identical output (section 2.1).
	paths := make([]string, 0, len(fileMap))
	for p := range fileMap {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	entries := make([]schema.FileEntry, 0, len(paths))
	for _, p := range paths {
		e := fileMap[p]
		// Sort each per-category list for determinism. Security/secrets/
		// platforms sort by line_start then id; endpoints sort by method
		// then path; tables sort lexicographically.
		sortFindingRefs(e.Security)
		sortFindingRefs(e.Secrets)
		sortFindingRefs(e.Platforms)
		sortEndpointRefs(e.Endpoints)
		sort.Strings(e.Tables)
		entries = append(entries, *e)
	}

	return entries
}

// buildModuleEntries aggregates file-level entries into per-module counts.
// See moduleKey for what counts as a module.
func buildModuleEntries(files []schema.FileEntry) []schema.ModuleEntry {
	type moduleAcc struct {
		security  int
		secrets   int
		platforms int
		endpoints int
		tables    int
		commits   int
		files     int
	}
	modMap := make(map[string]*moduleAcc)

	for _, f := range files {
		mod := moduleKey(f.Path)
		m, ok := modMap[mod]
		if !ok {
			m = &moduleAcc{}
			modMap[mod] = m
		}
		m.security += len(f.Security)
		m.secrets += len(f.Secrets)
		m.platforms += len(f.Platforms)
		m.endpoints += len(f.Endpoints)
		m.tables += len(f.Tables)
		m.commits += f.Commits
		m.files++
	}

	// Collect keys, sort, emit from sorted slice (section 2.1).
	keys := make([]string, 0, len(modMap))
	for k := range modMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	entries := make([]schema.ModuleEntry, 0, len(keys))
	for _, k := range keys {
		m := modMap[k]
		entries = append(entries, schema.ModuleEntry{
			Module:     k,
			Security:   m.security,
			Secrets:    m.secrets,
			Platforms:  m.platforms,
			Endpoints:  m.endpoints,
			Tables:     m.tables,
			Commits:    m.commits,
			TotalFiles: m.files,
		})
	}
	return entries
}

// sourceContainers are directory names that hold a project's code without
// naming any part of it. They are the reason moduleKey does not simply take
// the first path component.
var sourceContainers = map[string]bool{
	"src": true, "lib": true, "app": true, "apps": true,
	"internal": true, "pkg": true, "cmd": true,
	"packages": true, "services": true, "modules": true,
}

// moduleKey names the module a file belongs to: its top-level directory,
// descending one level when that directory only contains the code rather
// than naming part of it. Files at the repository root belong to ".".
//
// The descent matters because a great many repositories put everything under
// src/ or app/. Keying on the first component alone collapsed every one of
// those to a single module, which makes by_module.json a one-row file saying
// nothing -- on exactly the large repositories this index is for.
//
// This is a path heuristic, not the check stage's structural classification.
// An earlier comment here claimed it was ClassifyStructure's; it is not, and
// ClassifyStructure yields a style (layered, domain_organized, flat) rather
// than a list of modules, so there is nothing there to reuse directly.
func moduleKey(filePath string) string {
	dir := path.Dir(path.Clean(filePath))
	if dir == "." || dir == "/" {
		return "."
	}
	parts := strings.Split(dir, "/")
	if sourceContainers[parts[0]] && len(parts) > 1 {
		return parts[0] + "/" + parts[1]
	}
	return parts[0]
}

// sortFindingRefs sorts by line_start ascending, then by id ascending. Ties on
// line must break on a stable key or two findings on one line swap between runs
// (section 2.1).
func sortFindingRefs(refs []schema.FindingRef) {
	sort.Slice(refs, func(i, j int) bool {
		if refs[i].LineStart != refs[j].LineStart {
			return refs[i].LineStart < refs[j].LineStart
		}
		return refs[i].ID < refs[j].ID
	})
}

// sortEndpointRefs sorts by method then path for deterministic output.
func sortEndpointRefs(refs []schema.EndpointRef) {
	sort.Slice(refs, func(i, j int) bool {
		if refs[i].Method != refs[j].Method {
			return refs[i].Method < refs[j].Method
		}
		return refs[i].Path < refs[j].Path
	})
}

// withinRepo reports whether a slash-separated path names a file that exists
// inside the scanned tree. An empty repoPath disables the check, which is what
// the unit tests want when they supply synthetic results with no tree behind
// them.
func withinRepo(repoPath, slashPath string) bool {
	if repoPath == "" {
		return true
	}
	_, err := os.Stat(filepath.Join(repoPath, filepath.FromSlash(slashPath)))
	return err == nil
}
