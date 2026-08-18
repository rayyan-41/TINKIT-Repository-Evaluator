package engine

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

var layerNouns = map[string]bool{
	"controllers":  true,
	"services":     true,
	"models":       true,
	"views":        true,
	"repositories": true,
	"handlers":     true,
	"middleware":   true,
	"dto":          true,
	"utils":        true,
	"helpers":      true,
	"validators":   true,
}

var domainPatterns = []string{
	"auth", "billing", "payments", "orders", "users", "accounts",
	"admin", "dashboard", "api", "web", "app", "core", "common",
	"shared", "internal", "external", "public", "private",
}

type ClassificationResult struct {
	Style      schema.CodeOrgStyle
	Confidence schema.Confidence
	Signals    []string
	GroupingStrategy map[string]schema.GroupingStrategy
}

func ClassifyStructure(repoPath string) ClassificationResult {
	topDirs := getTopLevelDirs(repoPath)

	if len(topDirs) == 0 {
		return ClassificationResult{
			Style:      schema.StyleFlat,
			Confidence: schema.ConfidenceHigh,
			Signals:    []string{"no top-level directories found"},
			GroupingStrategy: defaultGroupingStrategy(schema.StyleFlat),
		}
	}

	layerCount := 0
	domainCount := 0
	var layerMatches []string
	var domainMatches []string

	for _, dir := range topDirs {
		lower := strings.ToLower(dir)
		if layerNouns[lower] {
			layerCount++
			layerMatches = append(layerMatches, lower)
		}
		if isDomainLike(lower) {
			domainCount++
			domainMatches = append(domainMatches, lower)
		}
	}

	var style schema.CodeOrgStyle
	var confidence schema.Confidence
	var signals []string

	if layerCount > 0 && domainCount > 0 {
		style = schema.StyleHybrid
		if layerCount > domainCount*2 {
			confidence = schema.ConfidenceMedium
		} else if domainCount > layerCount*2 {
			confidence = schema.ConfidenceMedium
		} else {
			confidence = schema.ConfidenceLow
		}
		signals = append(signals, "mixed layer and domain directories detected")
		if len(layerMatches) > 0 {
			signals = append(signals, "layer dirs: "+strings.Join(layerMatches, ", "))
		}
		if len(domainMatches) > 0 {
			signals = append(signals, "domain dirs: "+strings.Join(domainMatches, ", "))
		}
	} else if layerCount >= 2 {
		style = schema.StyleLayerOrganized
		if layerCount >= 4 {
			confidence = schema.ConfidenceHigh
		} else {
			confidence = schema.ConfidenceMedium
		}
		signals = append(signals, "top-level dirs matched technical-layer dictionary: "+strings.Join(layerMatches, ", "))
	} else if domainCount >= 2 {
		style = schema.StyleDomainOrganized
		if domainCount >= 3 {
			confidence = schema.ConfidenceHigh
		} else {
			confidence = schema.ConfidenceMedium
		}
		signals = append(signals, "top-level dirs look like business concepts: "+strings.Join(domainMatches, ", "))
	} else {
		style = schema.StyleFlat
		confidence = schema.ConfidenceLow
		signals = append(signals, "no clear organizational pattern in top-level directories")
	}

	return ClassificationResult{
		Style:            style,
		Confidence:       confidence,
		Signals:          signals,
		GroupingStrategy: defaultGroupingStrategy(style),
	}
}

func getTopLevelDirs(repoPath string) []string {
	entries, err := os.ReadDir(repoPath)
	if err != nil {
		return nil
	}

	var dirs []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") || name == "vendor" || name == "node_modules" {
			continue
		}
		dirs = append(dirs, name)
	}
	sort.Strings(dirs)
	return dirs
}

func isDomainLike(name string) bool {
	for _, p := range domainPatterns {
		if name == p {
			return true
		}
	}
	return false
}

func defaultGroupingStrategy(style schema.CodeOrgStyle) map[string]schema.GroupingStrategy {
	switch style {
	case schema.StyleDomainOrganized:
		return map[string]schema.GroupingStrategy{
			"api":        schema.GroupByDirectoryPrefix,
			"call_graph": schema.GroupByDirectoryPrefix,
			"database":   schema.GroupByDirectoryPrefix,
		}
	case schema.StyleLayerOrganized:
		return map[string]schema.GroupingStrategy{
			"api":        schema.GroupByFilenameStem,
			"call_graph": schema.GroupByFilenameStem,
			"database":   schema.GroupByFilenameStem,
		}
	case schema.StyleHybrid:
		return map[string]schema.GroupingStrategy{
			"api":        schema.GroupByDirectoryPrefix,
			"call_graph": schema.GroupByDirectoryPrefix,
			"database":   schema.GroupByDirectoryPrefix,
		}
	default:
		return map[string]schema.GroupingStrategy{
			"api":        schema.GroupBySizePagination,
			"call_graph": schema.GroupBySizePagination,
			"database":   schema.GroupBySizePagination,
		}
	}
}

type StemCluster struct {
	Stem  string
	Files []string
}

func ClusterByFilenameStem(repoPath string) []StemCluster {
	stemMap := make(map[string][]string)

	filepath.Walk(repoPath, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if shouldSkipDir(filepath.Dir(path)) {
			return filepath.SkipDir
		}

		stem := extractStem(path)
		if stem != "" {
			relPath, _ := filepath.Rel(repoPath, path)
			stemMap[stem] = append(stemMap[stem], relPath)
		}
		return nil
	})

	var clusters []StemCluster
	for stem, files := range stemMap {
		if len(files) >= 2 {
			sort.Strings(files)
			clusters = append(clusters, StemCluster{Stem: stem, Files: files})
		}
	}

	sort.Slice(clusters, func(i, j int) bool {
		return clusters[i].Stem < clusters[j].Stem
	})

	return clusters
}

func extractStem(path string) string {
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)

	stem = strings.TrimSuffix(stem, "_controller")
	stem = strings.TrimSuffix(stem, "_service")
	stem = strings.TrimSuffix(stem, "_model")
	stem = strings.TrimSuffix(stem, "_view")
	stem = strings.TrimSuffix(stem, "_repository")
	stem = strings.TrimSuffix(stem, "_handler")
	stem = strings.TrimSuffix(stem, "_middleware")
	stem = strings.TrimSuffix(stem, "-controller")
	stem = strings.TrimSuffix(stem, "-service")
	stem = strings.TrimSuffix(stem, "-model")
	stem = strings.TrimSuffix(stem, "Controller")
	stem = strings.TrimSuffix(stem, "Service")
	stem = strings.TrimSuffix(stem, "Model")
	stem = strings.TrimSuffix(stem, "Repository")

	if stem == base || stem == "" {
		return ""
	}
	return stem
}

func shouldSkipDir(path string) bool {
	base := filepath.Base(path)
	skipDirs := []string{".git", "node_modules", "vendor", ".tinkit", "__pycache__", ".venv", "venv"}
	for _, d := range skipDirs {
		if base == d {
			return true
		}
	}
	return false
}
