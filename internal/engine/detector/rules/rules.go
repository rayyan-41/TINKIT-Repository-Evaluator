package rules

type DetectorRule struct {
	Name                string              `yaml:"name"`
	Category            string              `yaml:"category"`
	Signals             []Signal            `yaml:"signals"`
	ConfidenceThreshold ConfidenceThreshold `yaml:"confidence_threshold"`
}

type Signal struct {
	Type    string  `yaml:"type"`
	Pattern string  `yaml:"pattern"`
	Weight  float64 `yaml:"weight"`
}

type ConfidenceThreshold struct {
	High   float64 `yaml:"high"`
	Medium float64 `yaml:"medium"`
}
