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

func (d *RuleDetector) Detect(repoPath string) (DetectionResult, error) {
	evaluator := NewSignalEvaluator(repoPath)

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

	confidence := matchedWeight / totalWeight

	var status schema.Status
	var conf schema.Confidence

	if confidence >= d.rule.ConfidenceThreshold.High {
		status = schema.StatusSucceeded
		conf = schema.ConfidenceHigh
	} else if confidence >= d.rule.ConfidenceThreshold.Medium {
		status = schema.StatusSucceeded
		conf = schema.ConfidenceMedium
	} else if confidence > 0 {
		status = schema.StatusSucceeded
		conf = schema.ConfidenceLow
	} else {
		status = schema.StatusNotApplicable
		conf = schema.ConfidenceLow
	}

	tools := []string{d.rule.Name}

	return DetectionResult{
		Status:     status,
		Confidence: conf,
		Signals:    signals,
		Tools:      tools,
	}, nil
}
