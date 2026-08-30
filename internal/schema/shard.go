package schema

type CategoryShard struct {
	TinkitSchemaVersion string    `json:"tinkit_schema_version"`
	Category            string    `json:"category"`
	Status              Status    `json:"status"`
	Reason              string    `json:"reason,omitempty"`
	Findings            []Finding `json:"findings"`
}

type SecurityShard = CategoryShard
type SecretsShard = CategoryShard
type DependenciesShard struct {
	TinkitSchemaVersion string    `json:"tinkit_schema_version"`
	Category            string    `json:"category"`
	Status              Status    `json:"status"`
	Reason              string    `json:"reason,omitempty"`
	Packages            []Package `json:"packages"`
}

type PlatformsShard struct {
	TinkitSchemaVersion string    `json:"tinkit_schema_version"`
	Category            string    `json:"category"`
	Status              Status    `json:"status"`
	Reason              string    `json:"reason,omitempty"`
	DetectedPlatforms   []string  `json:"detected_platforms"`
	IaCFindings         []Finding `json:"iac_findings"`
	Coverage            *Coverage `json:"coverage,omitempty"`
}

type DatabaseShard struct {
	TinkitSchemaVersion string        `json:"tinkit_schema_version"`
	Category            string        `json:"category"`
	Status              Status        `json:"status"`
	Reason              string        `json:"reason,omitempty"`
	Schemas             []TableSchema `json:"schemas"`
}

type CallGraphShard struct {
	TinkitSchemaVersion string     `json:"tinkit_schema_version"`
	Category            string     `json:"category"`
	Status              Status     `json:"status"`
	Reason              string     `json:"reason,omitempty"`
	EntryPoints         []string   `json:"entry_points"`
	Edges               []CallEdge `json:"edges"`
}

type GitHistoryShard struct {
	TinkitSchemaVersion string   `json:"tinkit_schema_version"`
	Category            string   `json:"category"`
	Status              Status   `json:"status"`
	Reason              string   `json:"reason,omitempty"`
	RecentCommits       []Commit `json:"recent_commits"`
	// FileChurn ranks the files touched most often across RecentCommits. It is
	// additive and optional: `getFilesChanged` already fetches every changed
	// filename per commit to compute Commit.FilesChanged and threw the names
	// away, forcing a consumer asking "which file changed the most?" to
	// recompute the same `git diff-tree` calls Tinkit had already made -- a
	// benchmark measured that recomputation as the single most expensive
	// question a Tinkit-assisted agent could ask, more expensive than asking
	// with no Tinkit output at all. `omitempty` keeps a repo with no commits
	// free of the key rather than emitting `null` or `[]`, and the field's
	// absence does not change how an existing consumer parses this shard, so
	// it does not bump TinkitSchemaVersion (section 8: only a breaking change
	// does).
	FileChurn []FileChurnEntry `json:"file_churn,omitempty"`
}

// FileChurnEntry is one file's rank in GitHistoryShard.FileChurn: how many of
// the shard's RecentCommits touched Path. Sorted by Commits descending, then
// Path ascending -- ties must break on path or the ranking is nondeterministic
// across runs of an identical repository (section 2.1 is a hard constraint,
// not a style preference).
type FileChurnEntry struct {
	Path    string `json:"path"`
	Commits int    `json:"commits"`
}
