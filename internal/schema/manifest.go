package schema

type TinkitManifest struct {
	TinkitSchemaVersion string                  `json:"tinkit_schema_version"`
	Run                 RunInfo                 `json:"run"`
	ToolVersions        map[string]ToolVersion  `json:"tool_versions"`
	Categories          map[string]CategoryInfo `json:"categories"`
}

type RunInfo struct {
	RunNumber     int    `json:"run_number"`
	Timestamp     string `json:"timestamp"`
	DurationSecs  int    `json:"duration_seconds"`
	CommitSHA     string `json:"commit_sha"`
	CommitMessage string `json:"commit_message"`
	Branch        string `json:"branch"`
	Mode          string `json:"mode"`
}

type CategoryInfo struct {
	Status             Status   `json:"status"`
	TotalFindings      int      `json:"total_findings,omitempty"`
	TotalPackages      int      `json:"total_packages,omitempty"`
	TotalEdges         int      `json:"total_edges,omitempty"`
	TotalTables        int      `json:"total_tables,omitempty"`
	TotalEndpoints     int      `json:"total_endpoints,omitempty"`
	TotalCommits       int      `json:"total_commits_captured,omitempty"`
	Path               string   `json:"path,omitempty"`
	Reason             string   `json:"reason,omitempty"`
	GroupedBy          string   `json:"grouped_by,omitempty"`
	GroupingConfidence string   `json:"grouping_confidence,omitempty"`
	Shards             []string `json:"shards,omitempty"`
	Index              string   `json:"index,omitempty"`
}

// AllCategories is every category a manifest describes, in a fixed order.
// Every one appears in every manifest, so a reader can tell an inapplicable
// category from an unsupported one.
var AllCategories = []string{
	"api",
	"call_graph",
	"database",
	"dependencies",
	"git_history",
	"platforms",
	"secrets",
	"security",
}
