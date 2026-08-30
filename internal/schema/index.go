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

// IndexInfo is the manifest-level pointer to the index, so a consumer discovers
// it by reading tinkit.json rather than by guessing a filename. Additive and
// omitempty: a scan that produced no index (or an older schema) serialises with
// no index key at all.
type IndexInfo struct {
	Path string `json:"path"`
}
