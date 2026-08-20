package detector

import (
	"github.com/rayyan-41/Tinkit/internal/engine/detector/rules"
	"github.com/rayyan-41/Tinkit/internal/schema"
)

type RuleDetector struct {
	rule rules.DetectorRule
}

func NewRuleDetector(rule rules.DetectorRule) *RuleDetector {
	return &RuleDetector{rule: rule}
}

func (d *RuleDetector) Name() string {
	return d.rule.Name
}

func (d *RuleDetector) Category() string {
	return d.rule.Category
}

func (d *RuleDetector) Signals() []rules.Signal {
	return d.rule.Signals
}

func (d *RuleDetector) Detect(evaluator *SignalEvaluator) (DetectionResult, error) {
	var totalWeight float64
	var matchedWeight float64
	var signals []string

	for _, sig := range d.rule.Signals {
		totalWeight += sig.Weight
		matched, signal, err := evaluator.EvaluateSignal(sig)
		if err != nil {
			continue
		}
		if matched {
			matchedWeight += sig.Weight
			signals = append(signals, signal)
		}
	}

	if totalWeight == 0 {
		return DetectionResult{
			Status:  schema.StatusNotApplicable,
			Signals: []string{"no signals defined"},
		}, nil
	}

	// Design doc §7.5 scores a rule by the *sum* of its matched signal weights
	// against fixed thresholds (its own example: 0.8 + 0.1 = 0.9 clears a 0.7
	// high threshold). Dividing by the total available weight instead made the
	// thresholds mean something different for every rule, and made adding a
	// signal to a rule quietly weaken it.
	score := matchedWeight

	var status schema.Status
	var conf schema.Confidence

	switch {
	case score >= d.rule.ConfidenceThreshold.High:
		status = schema.StatusSucceeded
		conf = schema.ConfidenceHigh
	case score >= d.rule.ConfidenceThreshold.Medium:
		status = schema.StatusSucceeded
		conf = schema.ConfidenceMedium
	default:
		// Anything below the medium threshold is not a detection. Treating any
		// non-zero score as "succeeded, low confidence" is what made a stray
		// manage.py in a subdirectory detect Django -- the §14 negative case.
		status = schema.StatusNotApplicable
		conf = schema.ConfidenceLow
	}

	tools := []string{d.rule.Name}

	return DetectionResult{
		Status:     status,
		Confidence: conf,
		Signals:    signals,
		Tools:      tools,
		Category:   d.rule.Category,
	}, nil
}
