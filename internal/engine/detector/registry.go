package detector

import (
	"github.com/rayyan-41/Tinkit/internal/engine/detector/rules"
	"github.com/rayyan-41/Tinkit/internal/schema"
)

type Registry struct {
	detectors []Detector
}

func NewRegistry(detectors []Detector) *Registry {
	return &Registry{detectors: detectors}
}

// RunAll evaluates every detector against one shared evaluator. Gathering the
// signals first means the repository is indexed once and its text files read
// once, rather than once per rule per pattern.
func (r *Registry) RunAll(repoPath string, excludes []string) (map[string]DetectionResult, error) {
	evaluator := NewSignalEvaluatorWithExcludes(repoPath, excludes)

	var signals []rules.Signal
	for _, d := range r.detectors {
		signals = append(signals, d.Signals()...)
	}
	evaluator.Prescan(signals)

	results := make(map[string]DetectionResult)
	for _, d := range r.detectors {
		result, err := d.Detect(evaluator)
		if err != nil {
			return nil, err
		}
		results[d.Name()] = result
	}
	return results, nil
}

func (r *Registry) GetDetectors() []Detector {
	return r.detectors
}

func BuildApplicability(results map[string]DetectionResult) map[string]schema.ApplicabilityEntry {
	applicability := make(map[string]schema.ApplicabilityEntry)

	categories := []string{"security", "secrets", "sca", "platforms", "db", "api", "call_graph"}

	for _, cat := range categories {
		best := findBestDetector(results, cat)
		if best != nil {
			applicability[cat] = schema.ApplicabilityEntry{
				Status: applicabilityFor(best.Status),
				Tools:  best.Tools,
				Reason: best.Signals[0],
			}
		} else {
			applicability[cat] = schema.ApplicabilityEntry{
				Status: schema.ApplicableNo,
				Reason: "no applicable detector found",
			}
		}
	}

	return applicability
}

func findBestDetector(results map[string]DetectionResult, category string) *DetectionResult {
	var best *DetectionResult
	for _, r := range results {
		if r.Status == schema.StatusNotApplicable {
			continue
		}
		best = &r
		break
	}
	return best
}

// applicabilityFor maps a detector's own verdict onto the applicability enum.
// A detector that matched says the stage applies; one whose confidence was too
// low to call either way says uncertain, which still runs the stage.
func applicabilityFor(s schema.Status) schema.Applicability {
	switch s {
	case schema.StatusNotApplicable:
		return schema.ApplicableNo
	case schema.StatusSucceeded:
		return schema.ApplicableYes
	default:
		return schema.ApplicableUncertain
	}
}
