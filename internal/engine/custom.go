package engine

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"

	"github.com/rayyan-41/Tinkit/internal/config"
	"github.com/rayyan-41/Tinkit/internal/schema"
)

type CustomDetectorResult struct {
	Name     string
	Category string
	Matched  bool
	Signals  []string
}

func RunCustomDetectors(repoPath string, detectors []config.CustomDetector) []CustomDetectorResult {
	var results []CustomDetectorResult

	for _, d := range detectors {
		matched, signals := evaluateCustomDetector(repoPath, d)
		results = append(results, CustomDetectorResult{
			Name:     d.Name,
			Category: d.Category,
			Matched:  matched,
			Signals:  signals,
		})
	}

	return results
}

func evaluateCustomDetector(repoPath string, d config.CustomDetector) (bool, []string) {
	re, err := regexp.Compile(d.GrepPattern)
	if err != nil {
		return false, nil
	}

	var signals []string
	matched := false

	switch d.MatchType {
	case "filename_stem":
		filepath.Walk(repoPath, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return nil
			}
			if shouldSkipDir(filepath.Dir(path)) {
				return filepath.SkipDir
			}
			base := info.Name()
			if re.MatchString(base) {
				matched = true
				relPath, _ := filepath.Rel(repoPath, path)
				signals = append(signals, "filename matched: "+relPath)
			}
			return nil
		})
	case "file_content":
		filepath.Walk(repoPath, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return nil
			}
			if shouldSkipDir(filepath.Dir(path)) {
				return filepath.SkipDir
			}
			if !isTextFile(path) {
				return nil
			}
			f, err := os.Open(path)
			if err != nil {
				return nil
			}
			defer f.Close()
			scanner := bufio.NewScanner(f)
			for scanner.Scan() {
				if re.MatchString(scanner.Text()) {
					matched = true
					relPath, _ := filepath.Rel(repoPath, path)
					signals = append(signals, "content matched in: "+relPath)
					return filepath.SkipAll
				}
			}
			return nil
		})
	}

	return matched, signals
}

func isTextFile(path string) bool {
	ext := filepath.Ext(path)
	textExts := map[string]bool{
		".go": true, ".py": true, ".js": true, ".ts": true,
		".java": true, ".rb": true, ".rs": true, ".yml": true,
		".yaml": true, ".json": true, ".toml": true, ".xml": true,
		".html": true, ".css": true, ".md": true, ".txt": true,
	}
	return textExts[ext]
}

func ApplyCustomDetectors(classification ClassificationResult, customResults []CustomDetectorResult) ClassificationResult {
	for _, r := range customResults {
		if r.Matched {
			classification.Signals = append(classification.Signals, "custom detector '"+r.Name+"' matched: "+r.Signals[0])
		}
	}
	return classification
}

func BuildCustomApplicability(customResults []CustomDetectorResult) map[string]schema.ApplicabilityEntry {
	applicability := make(map[string]schema.ApplicabilityEntry)

	for _, r := range customResults {
		if r.Matched {
			applicability[r.Category] = schema.ApplicabilityEntry{
				Status: schema.StatusSucceeded,
				Tools:  []string{r.Name},
				Reason: "custom detector matched",
			}
		}
	}

	return applicability
}
