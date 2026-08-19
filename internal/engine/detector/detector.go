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
	// Category is the detector rule's own category (api, db, language, sca,
	// iac, layer_noun). It used to be dropped here and every detection was
	// then reported as category "api", so the layer-noun dictionary surfaced
	// in frameworks_detected as if `controllers` were a web framework.
	Category string
}
