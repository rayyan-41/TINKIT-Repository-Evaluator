package engine

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/rayyan-41/Tinkit/internal/config"
	"github.com/rayyan-41/Tinkit/internal/engine/detector"
	"github.com/rayyan-41/Tinkit/internal/engine/detector/rules"
	"github.com/rayyan-41/Tinkit/internal/pathfilter"
	"github.com/rayyan-41/Tinkit/internal/schema"
)

func RunCheck(repoPath string, cfg *config.TinkitConfig) (*schema.TinkitCheck, error) {
	start := time.Now()

	absPath, err := filepath.Abs(repoPath)
	if err != nil {
		return nil, fmt.Errorf("resolving path: %w", err)
	}

	repoInfo := getRepoInfo(absPath)

	// One exclusion set for every walk the check performs, so what the config
	// excludes is excluded everywhere rather than in whichever walker happened
	// to be updated last.
	excluder := repoExcluder(cfg.Exclude)

	stats, err := computeStats(absPath, excluder)
	if err != nil {
		return nil, fmt.Errorf("computing stats: %w", err)
	}

	allRules, err := rules.LoadAllRules()
	if err != nil {
		return nil, fmt.Errorf("loading detector rules: %w", err)
	}

	var detectors []detector.Detector
	for _, rule := range allRules {
		detectors = append(detectors, detector.NewRuleDetector(rule))
	}

	registry := detector.NewRegistry(detectors)
	detResults, err := registry.RunAll(absPath, cfg.Exclude)
	if err != nil {
		return nil, fmt.Errorf("running detectors: %w", err)
	}

	frameworks := buildFrameworks(detResults)

	classification := ClassifyStructure(absPath, excluder)

	// Every custom detector greps the whole tree. Running the set once and
	// using the results twice halves that; the second call here re-ran the
	// entire set purely to build the applicability entries from it.
	var customResults []CustomDetectorResult
	if len(cfg.CustomDetectors) > 0 {
		customResults = RunCustomDetectors(absPath, cfg.CustomDetectors, excluder)
		classification = ApplyCustomDetectors(classification, customResults)
	}

	applicability := buildApplicability(detResults, stats, cfg)

	customApplicability := BuildCustomApplicability(customResults)
	for k, v := range customApplicability {
		if _, exists := applicability[k]; !exists {
			applicability[k] = v
		}
	}

	estimate := computeEstimate(stats)

	duration := time.Since(start)

	check := &schema.TinkitCheck{
		TinkitSchemaVersion: schema.TinkitSchemaVersion,
		CheckID:             uuid.New().String(),
		GeneratedAt:         time.Now().UTC().Format(time.RFC3339),
		DurationMs:          duration.Milliseconds(),
		Repo:                repoInfo,
		Stats:               stats,
		FrameworksDetected:  frameworks,
		CodeOrganization: schema.CodeOrganization{
			Style:                       classification.Style,
			Confidence:                  classification.Confidence,
			Signals:                     classification.Signals,
			RecommendedGroupingStrategy: classification.GroupingStrategy,
		},
		Applicability: applicability,
		Estimate:      estimate,
	}

	return check, nil
}

func getRepoInfo(repoPath string) schema.RepoInfo {
	info := schema.RepoInfo{
		Path:   repoPath,
		Branch: "unknown",
	}

	cmd := exec.Command("git", "-C", repoPath, "rev-parse", "HEAD")
	if output, err := cmd.Output(); err == nil {
		info.CommitSHA = strings.TrimSpace(string(output))
	}

	cmd = exec.Command("git", "-C", repoPath, "rev-parse", "--abbrev-ref", "HEAD")
	if output, err := cmd.Output(); err == nil {
		info.Branch = strings.TrimSpace(string(output))
	}

	cmd = exec.Command("git", "-C", repoPath, "status", "--porcelain")
	if output, err := cmd.Output(); err == nil {
		info.IsDirty = len(strings.TrimSpace(string(output))) > 0
	}

	return info
}

// countedFile is one source file and its line count.
type countedFile struct {
	rel  string
	lang string
	loc  int
}

// statsWorkers bounds the parallel line count. The work is one open, one
// streamed read and one close per file, so it is dominated by syscall latency
// rather than by CPU, and oversubscribing the cores is what actually keeps the
// disk busy. It is capped because a repository with a hundred thousand files
// should not open a hundred thousand handles at once.
func statsWorkers() int {
	n := runtime.NumCPU() * 4
	if n < 4 {
		n = 4
	}
	if n > 64 {
		n = 64
	}
	return n
}

func computeStats(repoPath string, excluder *pathfilter.Excluder) (schema.RepoStats, error) {
	stats := schema.RepoStats{}
	langMap := make(map[string]*schema.Language)
	var largestFiles []schema.LargestFile
	maxDepth := 0

	// The walk collects paths and the counting happens afterwards, in parallel.
	// Counting inline made `check` a strictly serial sequence of one file open
	// per source file, which on a 100k-LOC tree took fifteen seconds against
	// section 14's single-digit-second budget -- and the profile put nearly two
	// thirds of the whole run inside countLines, essentially all of it waiting
	// on the filesystem rather than doing work.
	type pending struct {
		rel  string
		path string
		lang string
	}
	var queue []pending

	err := walkRepo(repoPath, excluder, func(relPath, path string, info os.FileInfo) error {
		depth := strings.Count(relPath, "/")
		if depth > maxDepth {
			maxDepth = depth
		}

		stats.TotalFiles++

		lang := extensionToLanguage(filepath.Ext(path))
		if lang == "" {
			return nil
		}

		queue = append(queue, pending{rel: relPath, path: path, lang: lang})
		return nil
	})

	if err != nil {
		return stats, err
	}

	// Results are written to a slice indexed by position, not appended from the
	// workers, so the aggregation below sees the same order on every run
	// regardless of which goroutine finished first (section 2.1).
	counted := make([]countedFile, len(queue))
	var wg sync.WaitGroup
	next := make(chan int)

	go func() {
		for i := range queue {
			next <- i
		}
		close(next)
	}()

	for w := 0; w < statsWorkers(); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				loc, err := countLines(queue[i].path)
				if err != nil {
					// An unreadable file is not counted, exactly as before.
					continue
				}
				counted[i] = countedFile{rel: queue[i].rel, lang: queue[i].lang, loc: loc}
			}
		}()
	}
	wg.Wait()

	for _, c := range counted {
		if c.lang == "" {
			continue
		}

		stats.TotalLOC += c.loc

		if _, ok := langMap[c.lang]; !ok {
			langMap[c.lang] = &schema.Language{Name: c.lang}
		}
		langMap[c.lang].LOC += c.loc
		langMap[c.lang].FileCount++

		if len(largestFiles) < 10 || c.loc > largestFiles[len(largestFiles)-1].LOC {
			largestFiles = append(largestFiles, schema.LargestFile{Path: c.rel, LOC: c.loc})
			if len(largestFiles) > 10 {
				sortLargestFiles(largestFiles)
				largestFiles = largestFiles[:10]
			}
		}
	}

	stats.DirectoryDepth = maxDepth

	for _, lang := range langMap {
		if stats.TotalLOC > 0 {
			lang.Percent = float64(lang.LOC) / float64(stats.TotalLOC) * 100
		}
		stats.Languages = append(stats.Languages, *lang)
	}

	sortLanguages(stats.Languages)
	sortLargestFiles(largestFiles)
	stats.LargestFiles = largestFiles

	return stats, nil
}

func countLines(path string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	count := 0
	buf := make([]byte, 32*1024)
	for {
		n, err := f.Read(buf)
		if n > 0 {
			for _, b := range buf[:n] {
				if b == '\n' {
					count++
				}
			}
		}
		if err != nil {
			break
		}
	}
	if count == 0 {
		count = 1
	}
	return count, nil
}

func extensionToLanguage(ext string) string {
	langMap := map[string]string{
		".py": "Python", ".pyw": "Python",
		".js": "JavaScript", ".jsx": "JavaScript", ".mjs": "JavaScript",
		".ts": "TypeScript", ".tsx": "TypeScript",
		".go":   "Go",
		".java": "Java",
		".rb":   "Ruby",
		".rs":   "Rust",
		".c":    "C", ".h": "C",
		".cpp": "C++", ".cxx": "C++", ".cc": "C++", ".hpp": "C++",
		".cs":    "C#",
		".php":   "PHP",
		".swift": "Swift",
		".kt":    "Kotlin", ".kts": "Kotlin",
	}
	return langMap[ext]
}

func sortLanguages(langs []schema.Language) {
	for i := 1; i < len(langs); i++ {
		for j := i; j > 0 && langs[j].LOC > langs[j-1].LOC; j-- {
			langs[j], langs[j-1] = langs[j-1], langs[j]
		}
	}
}

func sortLargestFiles(files []schema.LargestFile) {
	for i := 1; i < len(files); i++ {
		for j := i; j > 0 && files[j].LOC > files[j-1].LOC; j-- {
			files[j], files[j-1] = files[j-1], files[j]
		}
	}
}

// buildFrameworks projects detector results onto the frameworks_detected block.
//
// Three defects lived here. Every entry was labelled category "api", so
// languages, package managers and IaC files all claimed to be web frameworks.
// The layer-noun dictionary used for structural classification (§7.2) was
// included too, so `controllers` and `services` appeared as detected
// frameworks. And the result map was iterated directly, so the output order
// changed between runs on an unchanged repo -- a straight violation of the
// §2.1 determinism constraint, and one the determinism test did not look at.
func buildFrameworks(detResults map[string]detector.DetectionResult) []schema.Framework {
	frameworks := make([]schema.Framework, 0, len(detResults))

	for name, result := range detResults {
		if result.Status != schema.StatusSucceeded {
			continue
		}
		// Layer nouns are an internal input to structural classification, not
		// something detected *in* the repo for a consumer to read.
		if result.Category == categoryLayerNoun {
			continue
		}

		category := result.Category
		if category == "" {
			category = "unknown"
		}

		frameworks = append(frameworks, schema.Framework{
			Name:       name,
			Category:   category,
			Confidence: result.Confidence,
			Signals:    result.Signals,
		})
	}

	sort.Slice(frameworks, func(i, j int) bool {
		if frameworks[i].Category != frameworks[j].Category {
			return frameworks[i].Category < frameworks[j].Category
		}
		return frameworks[i].Name < frameworks[j].Name
	})

	return frameworks
}

// categoryLayerNoun is the rule category holding the technical-layer noun
// dictionary from §7.6.
const categoryLayerNoun = "layer_noun"

func buildApplicability(detResults map[string]detector.DetectionResult, stats schema.RepoStats, cfg *config.TinkitConfig) map[string]schema.ApplicabilityEntry {
	applicability := make(map[string]schema.ApplicabilityEntry)

	hasManifests := false

	// The SAST engine covers roughly thirty languages. This used to ask whether
	// the repo was Python or JavaScript, which made `security` not_applicable
	// on a Java, Go, Ruby, C# or Rust repository that happened to carry no
	// recognized manifest -- silently reporting "no supported languages
	// detected" about languages the engine supports perfectly well.
	hasCode := false
	for _, lang := range stats.Languages {
		if lang.Name != "" && lang.FileCount > 0 {
			hasCode = true
			break
		}
	}

	manifestDetectors := map[string]bool{
		"pip": true, "poetry": true, "npm": true, "yarn": true, "pnpm": true,
		"Go modules": true, "Maven": true, "Gradle": true, "Cargo": true, "Bundler": true,
	}
	for name, result := range detResults {
		if result.Status == schema.StatusSucceeded && manifestDetectors[name] {
			hasManifests = true
		}
	}

	if cfg.Stages.Security {
		if hasCode || hasManifests {
			applicability["security"] = schema.ApplicabilityEntry{
				Status: schema.ApplicableYes,
				Tools:  []string{"opengrep"},
				Reason: "code detected",
			}
		} else {
			applicability["security"] = schema.ApplicabilityEntry{
				Status: schema.ApplicableNo,
				Reason: "no source files detected",
			}
		}
	}

	if cfg.Stages.Secrets {
		applicability["secrets"] = schema.ApplicabilityEntry{
			Status: schema.ApplicableYes,
			Tools:  []string{"trufflehog"},
			Reason: "always applicable",
		}
	}

	if cfg.Stages.SCA {
		if hasManifests {
			applicability["sca"] = schema.ApplicabilityEntry{
				Status: schema.ApplicableYes,
				Tools:  []string{"osv-scanner"},
				Reason: "manifest files found",
			}
		} else {
			applicability["sca"] = schema.ApplicabilityEntry{
				Status: schema.ApplicableNo,
				Reason: "no manifest files found",
			}
		}
	}

	if cfg.Stages.Platforms {
		hasIaC := false
		for name, result := range detResults {
			if result.Status == schema.StatusSucceeded && (name == "Terraform" || name == "Dockerfile" || name == "Docker Compose" || name == "Kubernetes" || name == "CloudFormation") {
				hasIaC = true
				break
			}
		}
		if hasIaC {
			applicability["platforms"] = schema.ApplicabilityEntry{
				Status: schema.ApplicableYes,
				Tools:  []string{"checkov"},
				Reason: "IaC files detected",
			}
		} else {
			applicability["platforms"] = schema.ApplicabilityEntry{
				Status: schema.ApplicableNo,
				Reason: "no IaC files detected",
			}
		}
	}

	if cfg.Stages.DB {
		hasORM := false
		for name, result := range detResults {
			if result.Status == schema.StatusSucceeded && isORM(name) {
				hasORM = true
				break
			}
		}

		// Raw JDBC, Go's database/sql, and any migration-driven codebase
		// define their schema in .sql DDL and never touch an ORM at all, so
		// hasORM alone reported "no ORM detected" on a repo with ten CREATE
		// TABLE statements sitting in db-init/01-init.sql -- technically true
		// and useless. hasSQLDDL (rules/data/sql_ddl.yaml) is a second,
		// independent path to the same applicable status; orm-introspect
		// handles both extraction paths (see internal/adapters/sql_ddl.go).
		hasSQLDDL := false
		for name, result := range detResults {
			if result.Status == schema.StatusSucceeded && name == "Raw SQL DDL" {
				hasSQLDDL = true
				break
			}
		}

		switch {
		case hasORM:
			applicability["db"] = schema.ApplicabilityEntry{
				Status: schema.ApplicableYes,
				Tools:  []string{"orm-introspect"},
				Reason: "ORM detected",
			}
		case hasSQLDDL:
			applicability["db"] = schema.ApplicabilityEntry{
				Status: schema.ApplicableYes,
				Tools:  []string{"orm-introspect"},
				// Naming the real source matters: a reader who sees "ORM
				// detected" here would go looking for one that does not
				// exist in this repo.
				Reason: "SQL DDL detected (CREATE TABLE)",
			}
		default:
			applicability["db"] = schema.ApplicabilityEntry{
				Status: schema.ApplicableNo,
				Reason: "no ORM or SQL DDL detected",
			}
		}
	}

	if cfg.Stages.API {
		hasFramework := false
		for name, result := range detResults {
			if result.Status == schema.StatusSucceeded && isWebFramework(name) {
				hasFramework = true
				break
			}
		}
		if hasFramework {
			applicability["api"] = schema.ApplicabilityEntry{
				Status: schema.ApplicableYes,
				Tools:  []string{"openapi-native"},
				Reason: "web framework detected",
			}
		} else {
			applicability["api"] = schema.ApplicabilityEntry{
				Status: schema.ApplicableNo,
				Reason: "no web framework detected",
			}
		}
	}

	if cfg.Stages.CallGraph {
		// Whether edges can actually be produced depends on call_graph.rules,
		// which the adapter checks; from here the question is only whether
		// there is code to trace through.
		if hasCode {
			applicability["call_graph"] = schema.ApplicabilityEntry{
				Status: schema.ApplicableYes,
				Tools:  []string{"opengrep"},
				Reason: "code detected",
			}
		} else {
			applicability["call_graph"] = schema.ApplicabilityEntry{
				Status: schema.ApplicableNo,
				Reason: "no source files detected",
			}
		}
	}

	// A stage switched off in the config is not the same fact as a stage that
	// does not apply to the repo. Omitting it entirely -- which is what used to
	// happen -- left a reader unable to tell whether Tinkit considered the
	// category at all.
	disabled := map[string]bool{
		"security":   !cfg.Stages.Security,
		"secrets":    !cfg.Stages.Secrets,
		"sca":        !cfg.Stages.SCA,
		"platforms":  !cfg.Stages.Platforms,
		"db":         !cfg.Stages.DB,
		"api":        !cfg.Stages.API,
		"call_graph": !cfg.Stages.CallGraph,
	}
	for cat, off := range disabled {
		if off {
			applicability[cat] = schema.ApplicabilityEntry{
				Status: schema.ApplicableNo,
				Reason: "disabled by config (stages." + cat + " = false)",
			}
		}
	}

	return applicability
}

func isORM(name string) bool {
	orms := map[string]bool{
		"SQLAlchemy": true, "Prisma": true, "Django ORM": true,
		"TypeORM": true, "Hibernate": true, "ActiveRecord": true,
	}
	return orms[name]
}

func isWebFramework(name string) bool {
	frameworks := map[string]bool{
		"FastAPI": true, "Django": true, "Flask": true,
		"Express": true, "NestJS": true, "Spring Boot": true,
		"Ruby on Rails": true,
	}
	return frameworks[name]
}

func computeEstimate(stats schema.RepoStats) schema.Estimate {
	if stats.TotalLOC < 100000 {
		return schema.Estimate{
			RecommendedMode:          "complete",
			EstimatedDurationSeconds: stats.TotalLOC / 300,
			Reasoning:                "repo under 100k LOC; full-depth run is feasible",
		}
	} else if stats.TotalLOC < 500000 {
		return schema.Estimate{
			RecommendedMode:          "complete",
			EstimatedDurationSeconds: stats.TotalLOC / 200,
			Reasoning:                "mid-size repo; full-depth run recommended",
		}
	} else {
		return schema.Estimate{
			RecommendedMode:          "fast",
			EstimatedDurationSeconds: stats.TotalLOC / 500,
			Reasoning:                "large repo; consider fast mode or incremental scanning",
		}
	}
}
