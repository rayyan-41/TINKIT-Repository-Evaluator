package schema

type TinkitDiff struct {
	TinkitSchemaVersion string                  `json:"tinkit_schema_version"`
	Compared            DiffCompared            `json:"compared"`
	Summary             DiffSummary             `json:"summary"`
	Categories          map[string]DiffCategory `json:"categories"`
}

type DiffCompared struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type DiffSummary struct {
	New       int `json:"new"`
	Resolved  int `json:"resolved"`
	Modified  int `json:"modified"`
	Unchanged int `json:"unchanged"`
}

type DiffCategory struct {
	New      []Finding               `json:"new"`
	Resolved []Finding               `json:"resolved"`
	Modified []DiffModified          `json:"modified"`
	Shards   map[string]DiffCategory `json:"shards,omitempty"`
}

type DiffModified struct {
	ID     string  `json:"id"`
	Before Finding `json:"before"`
	After  Finding `json:"after"`
}
