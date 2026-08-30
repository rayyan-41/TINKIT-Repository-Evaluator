package schema

// FileIndex is the inverted index that maps every file path mentioned in any
// category back to the records that name it. It exists so a consuming agent can
// ask "what touches auth/routes.py?" without opening every shard and joining
// them on file path -- the join Tinkit exists to have already done.
//
// There is no design-doc section to cite here: the index is new, and §14 is
// Testing & Validation Strategy. An unresolvable § reference is worse than
// none, because this repo's convention is that every one of them can be
// looked up.
//
// Paths appear only if at least one record names them. This is an index, not a
// directory listing: listing every file in the repository would be enormous and
// was the mistake the previous coverage-metadata attempt made.
type FileIndex struct {
	TinkitSchemaVersion string      `json:"tinkit_schema_version"`
	Files               []FileEntry `json:"files"`
}

// FileEntry is one file's cross-category record. Per-category slices are
// omitempty so a file named by only one category carries no empty arrays for
// the others -- the JSON stays small, which matters because an agent reads this
// file to decide what to open next.
type FileEntry struct {
	Path      string        `json:"path"`
	Security  []FindingRef  `json:"security,omitempty"`
	Secrets   []FindingRef  `json:"secrets,omitempty"`
	Platforms []FindingRef  `json:"platforms,omitempty"`
	Endpoints []EndpointRef `json:"endpoints,omitempty"`
	Tables    []string      `json:"tables,omitempty"`
	Commits   int           `json:"commits,omitempty"`
}

// FindingRef is a compact reference to a finding in a security, secrets, or
// platforms shard. It carries enough identity to locate the full record --
// schema.ComputeFindingID gives findings a stable id -- without inlining the
// whole finding, because the index is a navigation aid, not a cache.
type FindingRef struct {
	ID        string `json:"id"`
	RuleID    string `json:"rule_id"`
	LineStart int    `json:"line_start"`
	Severity  string `json:"severity,omitempty"`
}

// EndpointRef is a compact reference to an endpoint in an API shard.
type EndpointRef struct {
	Method  string `json:"method"`
	Path    string `json:"path"`
	Handler string `json:"handler,omitempty"`
}

// ModuleIndex rolls the file-level index up one level, keyed by the structural
// classification the check stage already computes (ClassifyStructure). Counts
// per category are enough here; the file-level detail lives in FileIndex.
type ModuleIndex struct {
	TinkitSchemaVersion string        `json:"tinkit_schema_version"`
	Modules             []ModuleEntry `json:"modules"`
}

// ModuleEntry is one module's aggregate record. A module is the top-level
// directory the classifier identified -- using the same notion of "module" the
// check stage already established, rather than inventing a second scheme.
type ModuleEntry struct {
	Module     string `json:"module"`
	Security   int    `json:"security,omitempty"`
	Secrets    int    `json:"secrets,omitempty"`
	Platforms  int    `json:"platforms,omitempty"`
	Endpoints  int    `json:"endpoints,omitempty"`
	Tables     int    `json:"tables,omitempty"`
	Commits    int    `json:"commits,omitempty"`
	TotalFiles int    `json:"total_files"`
}

// EdgeIndex is the co-location edge index: pairs of records that share a
// location (same file and line, same file, or a finding in an endpoint file).
// It exists so a consuming agent can answer "what else touches this place in
// the code?" without opening every shard and joining them — the join Tinkit
// exists to have already done.
//
// Edges are bounded per file to prevent quadratic blowup in large
// repositories: a file with N findings yields at most N*(N-1)/2 same_file
// pairs, which can dwarf every other output file combined.
type EdgeIndex struct {
	TinkitSchemaVersion string  `json:"tinkit_schema_version"`
	Edges               []Edge  `json:"edges"`
}

// Edge is one co-location relationship between two records. The relation
// names what produced the edge (same_line, same_file, in_endpoint_file);
// from and to identify the two endpoints; file and line locate them.
type Edge struct {
	Relation string       `json:"relation"`
	File     string       `json:"file"`
	Line     int          `json:"line"`
	From     EdgeEndpoint `json:"from"`
	To       EdgeEndpoint `json:"to"`
}

// EdgeEndpoint is a compact reference to one endpoint of an edge. Findings
// use schema.ComputeFindingID; endpoints use a synthetic id derived from
// method + path + file.
type EdgeEndpoint struct {
	Category string `json:"category"`
	ID       string `json:"id"`
}

// IndexInfo is the manifest-level pointer to the index, so a consumer discovers
// it by reading tinkit.json rather than by guessing a filename. Additive and
// omitempty: a scan that produced no index (or an older schema) serialises with
// no index key at all.
type IndexInfo struct {
	Path string `json:"path"`
}

// SymbolIndex maps symbol names to the files and lines that define them. It is
// the answer to "where is this function defined?" -- the single most common
// question an agent shells out to grep for, and stopping that is Tinkit's
// entire purpose. universal-ctags is already pinned, downloaded and
// smoke-tested; this index is what makes it contribute to the output.
//
// Symbols are sorted by name, then by file, then by line -- ties must break on
// a stable key or two definitions with the same name swap between runs
// (section 2.1).
type SymbolIndex struct {
	TinkitSchemaVersion string        `json:"tinkit_schema_version"`
	Symbols             []SymbolEntry `json:"symbols"`
}

// SymbolEntry is one symbol name's definition list. A name that appears in
// multiple files (overloaded, re-exported, or simply duplicated) carries all
// locations, because a consuming agent needs every definition, not just the
// first one the indexer happened to visit.
type SymbolEntry struct {
	Name string           `json:"name"`
	Defs []SymbolLocation `json:"defs"`
}

// SymbolLocation is one definition site: the file, the line, and the kind
// ctags reports (function, class, method, variable, struct, ...). The kind
// comes directly from ctags with no remapping, so a consumer can filter on
// it without guessing what Tinkit translated.
type SymbolLocation struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Kind string `json:"kind"`
}

// HotspotIndex ranks files by churn against finding density, both of which
// already exist in the results. This is a join, not a judgement: the two
// component numbers are emitted alongside the ranking so a consumer can see
// what produced the order and disagree with it. No risk score, no severity
// weighting, no label like "critical file" -- if a reader cannot recompute
// the ordering from the numbers printed, the index has synthesised rather
// than indexed (design doc §1).
//
// Capped at hotspotTopN entries, matching the churn ranking's existing
// fileChurnTopN.
type HotspotIndex struct {
	TinkitSchemaVersion string         `json:"tinkit_schema_version"`
	Hotspots            []HotspotEntry `json:"hotspots"`
}

// HotspotEntry is one file's hotspot record. Churn is the number of commits
// that touched this file in the git_history window; Findings is the total
// count of security + secrets + platforms findings in this file. The two
// numbers are the components of the ranking; a consumer that wants a
// different weighting can recompute from them.
type HotspotEntry struct {
	Path     string `json:"path"`
	Churn    int    `json:"churn"`
	Findings int    `json:"findings"`
}
