package detector

import (
	"github.com/rayyan-41/Tinkit/internal/engine/detector/rules"
	"github.com/rayyan-41/Tinkit/internal/schema"
)

type Detector interface {
	Name() string
	Category() string
	// Signals is what the detector will ask about, declared up front so the
	// registry can answer every rule's content patterns in one pass over the
	// repository instead of one pass per pattern.
	Signals() []rules.Signal
	// Detect evaluates against a shared, already-indexed evaluator rather than
	// building its own from a path.
	Detect(e *SignalEvaluator) (DetectionResult, error)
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
