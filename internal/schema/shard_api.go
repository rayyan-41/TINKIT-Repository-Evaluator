package schema

type APIIndex struct {
	TinkitSchemaVersion string        `json:"tinkit_schema_version"`
	Category            string        `json:"category"`
	GroupedBy           string        `json:"grouped_by"`
	GroupingConfidence  string        `json:"grouping_confidence"`
	TotalEndpoints      int           `json:"total_endpoints"`
	Shards              []APIShardRef `json:"shards"`
}

type APIShardRef struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
	Path  string `json:"path"`
}

type APIShard struct {
	TinkitSchemaVersion string     `json:"tinkit_schema_version"`
	Shard               string     `json:"shard"`
	Endpoints           []Endpoint `json:"endpoints"`
}
