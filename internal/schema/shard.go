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
}
