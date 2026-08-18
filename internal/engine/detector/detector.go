package detector

import "github.com/rayyan-41/Tinkit/internal/schema"

type Detector interface {
	Name() string
	Category() string
	Detect(repoPath string) (DetectionResult, error)
}

type DetectionResult struct {
	Status     schema.Status
	Confidence schema.Confidence
	Signals    []string
	Tools      []string
}
