package schema

type TinkitManifest struct {
	TinkitSchemaVersion string                  `json:"tinkit_schema_version"`
	Run                 RunInfo                 `json:"run"`
	ToolVersions        map[string]ToolVersion  `json:"tool_versions"`
	Categories          map[string]CategoryInfo `json:"categories"`
	// Index points at the inverted index (.tinkit/latest/index/), so a
	// consumer discovers it by reading tinkit.json rather than by guessing
	// a filename. Additive and omitempty: an older schema or a scan that
	// produced no index serialises with no index key at all.
	Index *IndexInfo `json:"index,omitempty"`
	// Summary frames the repository in one read, so a consumer does not open
	// nine files to learn how big it is. Additive and omitempty.
	Summary *Summary `json:"summary,omitempty"`
}

// Summary frames the repository in one read: how big it is and how many
// findings it carries. Every value is moved from output the run already
// produced, not derived — no risk scores, no ratios, no narrative synthesis
// (§1). The block is additive and omitempty so it does not bump
// tinkit_schema_version.
type Summary struct {
	TotalFiles     int               `json:"total_files"`
	TotalLOC       int               `json:"total_loc"`
	Languages      []LanguageSummary `json:"languages"`
	Organization   string            `json:"code_organization"`
	BySeverity     map[string]int    `json:"findings_by_severity"`
	TotalFindings  int               `json:"total_findings"`
	TotalPackages  int               `json:"total_packages,omitempty"`
	TotalEndpoints int               `json:"total_endpoints,omitempty"`
	TotalTables    int               `json:"total_tables,omitempty"`
	TotalCommits   int               `json:"total_commits_captured,omitempty"`
}

// LanguageSummary is the subset of Language the summary needs — name, file
// count, and lines of code — so the summary carries no weighting or
// percentage that a consumer could mistake for an independent computation.
type LanguageSummary struct {
	Name  string `json:"name"`
	Files int    `json:"files"`
	LOC   int    `json:"loc"`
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
	// DurationMS is how long this stage took. Without it a slow scan gives no
	// clue which stage to configure away, and the run total says only that
	// something was slow.
	DurationMS int64 `json:"duration_ms,omitempty"`
	// Coverage records whether the tool could read the inputs that were
	// present. Additive and omitempty: a category that reports none
	// serialises with no coverage key at all, and existing output stays
	// byte-identical (section 2.1).
	Coverage *Coverage `json:"coverage,omitempty"`
}

// Coverage describes whether the tool that ran a stage could read the inputs
// that were present. A stage can succeed_empty because the repo is clean, or
// because the tool has no framework for the input format it was given -- these
// are different facts and a consumer must be able to distinguish them.
//
// Coverage is orthogonal to Status (section 2.2): a stage can succeed with
// partial coverage, or return empty with full coverage. It is additive and
// omitempty, so it does not bump tinkit_schema_version.
type Coverage struct {
	InputsPresent  []string       `json:"inputs_present"`
	InputsAnalyzed []string       `json:"inputs_analyzed"`
	InputsSkipped  []SkippedInput `json:"inputs_skipped"`
}

// SkippedInput is one file the tool could not read, with the reason it was
// skipped. The reason must name the tool and its version -- "unsupported"
// alone is not a reason.
type SkippedInput struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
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
	"symbols",
}
