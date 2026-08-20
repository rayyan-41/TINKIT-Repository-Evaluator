package config

func DefaultConfig() *TinkitConfig {
	return &TinkitConfig{
		Mode:    "auto",
		Exclude: []string{"vendor/", "node_modules/", "*.min.js"},
		Stages: StagesConfig{
			Security:  true,
			Secrets:   true,
			SCA:       true,
			Platforms: true,
			DB:        true,
			API:       true,
			CallGraph: true,
		},
		Security: SecurityConfig{
			Rules: "auto",
		},
		CodeQL: CodeQLConfig{
			Enabled: false,
		},
		Concurrency: ConcurrencyConfig{
			MaxParallelStages: "auto",
		},
		Timeouts: TimeoutsConfig{
			PerStageSeconds: 600,
		},
		Incremental: IncrementalConfig{
			Enabled: "auto",
		},
	}
}

var ValidTopLevelKeys = []string{
	"mode", "exclude", "stages", "security", "call_graph", "codeql", "concurrency",
	"timeouts", "incremental", "custom_detectors",
}

var ValidSecurityKeys = []string{"rules"}

var ValidCallGraphKeys = []string{"rules"}

var ValidStagesKeys = []string{
	"security", "secrets", "sca", "platforms", "db", "api", "call_graph",
}

var ValidCodeQLKeys = []string{"enabled"}

var ValidConcurrencyKeys = []string{"max_parallel_stages"}

var ValidTimeoutsKeys = []string{"per_stage_seconds"}

var ValidIncrementalKeys = []string{"enabled"}

var ValidCustomDetectorKeys = []string{
	"name", "category", "grep_pattern", "match_type",
}

var ValidModeValues = []string{"auto", "fast", "complete"}

var ValidIncrementalValues = []string{"auto", "true", "false"}

// §12 permits "auto" or an explicit integer.
var ValidConcurrencyValues = []string{"auto", "<positive integer>"}

var ValidMatchTypeValues = []string{"filename_stem", "route_prefix", "directory_prefix"}
