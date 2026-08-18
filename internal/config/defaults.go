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
	"mode", "exclude", "stages", "codeql", "concurrency",
	"timeouts", "incremental", "custom_detectors",
}

var ValidStagesKeys = []string{
	"security", "secrets", "sca", "platforms", "db", "api", "call_graph",
}

var ValidModeValues = []string{"auto", "fast", "complete"}

var ValidIncrementalValues = []string{"auto", "true", "false"}

var ValidConcurrencyValues = []string{"auto"}
