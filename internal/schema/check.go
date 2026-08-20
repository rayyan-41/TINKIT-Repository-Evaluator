package schema

type TinkitCheck struct {
	TinkitSchemaVersion string                        `json:"tinkit_schema_version"`
	CheckID             string                        `json:"check_id"`
	GeneratedAt         string                        `json:"generated_at"`
	DurationMs          int64                         `json:"duration_ms"`
	Repo                RepoInfo                      `json:"repo"`
	Stats               RepoStats                     `json:"stats"`
	FrameworksDetected  []Framework                   `json:"frameworks_detected"`
	CodeOrganization    CodeOrganization              `json:"code_organization"`
	Applicability       map[string]ApplicabilityEntry `json:"applicability"`
	Estimate            Estimate                      `json:"estimate"`
}

type RepoInfo struct {
	Path      string `json:"path"`
	CommitSHA string `json:"commit_sha"`
	Branch    string `json:"branch"`
	IsDirty   bool   `json:"is_dirty"`
}

type RepoStats struct {
	TotalFiles     int           `json:"total_files"`
	TotalLOC       int           `json:"total_loc"`
	Languages      []Language    `json:"languages"`
	LargestFiles   []LargestFile `json:"largest_files"`
	DirectoryDepth int           `json:"directory_depth"`
}

type CodeOrganization struct {
	Style                       CodeOrgStyle                `json:"style"`
	Confidence                  Confidence                  `json:"confidence"`
	Signals                     []string                    `json:"signals"`
	RecommendedGroupingStrategy map[string]GroupingStrategy `json:"recommended_grouping_strategy"`
}

type Estimate struct {
	RecommendedMode          string `json:"recommended_mode"`
	EstimatedDurationSeconds int    `json:"estimated_duration_seconds"`
	Reasoning                string `json:"reasoning"`
}
