package adapters

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

type APIExtractAdapter struct{}

func NewAPIExtractAdapter() *APIExtractAdapter {
	return &APIExtractAdapter{}
}

func (a *APIExtractAdapter) Name() string {
	return "api-extract"
}

func (a *APIExtractAdapter) Category() string {
	return "api"
}

func (a *APIExtractAdapter) IsApplicable(check *schema.TinkitCheck) bool {
	entry, ok := check.Applicability["api"]
	return ok && entry.Status != schema.StatusNotApplicable
}

func (a *APIExtractAdapter) Run(ctx context.Context, repoPath string, opts RunOptions) (*CategoryResult, error) {
	endpoints, err := extractEndpoints(repoPath)
	if err != nil {
		return &CategoryResult{
			Category: "api",
			Status:   schema.StatusFailed,
			Reason:   err.Error(),
		}, nil
	}

	status := schema.StatusSucceededEmpty
	if len(endpoints) > 0 {
		status = schema.StatusSucceeded
	}

	return &CategoryResult{
		Category:  "api",
		Status:    status,
		Endpoints: endpoints,
	}, nil
}

var (
	fastapiRouteRe = regexp.MustCompile(`@app\.(get|post|put|delete|patch)\(\s*["']([^"']+)["']`)
	flaskRouteRe   = regexp.MustCompile(`@app\.route\(\s*["']([^"']+)["'].*methods\s*=\s*\[["'](\w+)["']\]`)
	djangoUrlRe    = regexp.MustCompile(`path\(\s*["']([^"']+)["']`)
	expressRouteRe = regexp.MustCompile(`\bapp\.(get|post|put|delete|patch)\(\s*["']([^"']+)["']`)
	springMappingRe = regexp.MustCompile(`@(Get|Post|Put|Delete|Patch|Request)Mapping\(\s*["']([^"']+)["']`)
	railsRouteRe   = regexp.MustCompile(`^\s+(get|post|put|delete|patch)\s+["']([^"']+)["']`)
)

func extractEndpoints(repoPath string) ([]schema.Endpoint, error) {
	var endpoints []schema.Endpoint

	err := filepath.Walk(repoPath, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if shouldSkipDir(filepath.Dir(path)) {
			return filepath.SkipDir
		}

		ext := filepath.Ext(path)
		if ext != ".py" && ext != ".js" && ext != ".ts" && ext != ".java" && ext != ".rb" {
			return nil
		}

		eps, err := extractEndpointsFromFile(repoPath, path)
		if err != nil {
			return nil
		}
		endpoints = append(endpoints, eps...)

		return nil
	})

	return endpoints, err
}

func extractEndpointsFromFile(repoPath, path string) ([]schema.Endpoint, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	relPath, _ := filepath.Rel(repoPath, path)
	var endpoints []schema.Endpoint
	var currentHandler string

	scanner := bufio.NewScanner(f)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := scanner.Text()

		if m := fastapiRouteRe.FindStringSubmatch(line); m != nil {
			endpoints = append(endpoints, schema.Endpoint{
				Method:  strings.ToUpper(m[1]),
				Path:    m[2],
				Handler: relPath + "::" + currentHandler,
				File:    relPath,
			})
		}

		if m := flaskRouteRe.FindStringSubmatch(line); m != nil {
			endpoints = append(endpoints, schema.Endpoint{
				Method:  strings.ToUpper(m[2]),
				Path:    m[1],
				Handler: relPath + "::" + currentHandler,
				File:    relPath,
			})
		}

		if m := expressRouteRe.FindStringSubmatch(line); m != nil {
			endpoints = append(endpoints, schema.Endpoint{
				Method:  strings.ToUpper(m[1]),
				Path:    m[2],
				Handler: relPath + "::" + currentHandler,
				File:    relPath,
			})
		}

		if m := springMappingRe.FindStringSubmatch(line); m != nil {
			endpoints = append(endpoints, schema.Endpoint{
				Method:  strings.ToUpper(m[1]),
				Path:    m[2],
				Handler: relPath + "::" + currentHandler,
				File:    relPath,
			})
		}

		if m := railsRouteRe.FindStringSubmatch(line); m != nil {
			endpoints = append(endpoints, schema.Endpoint{
				Method:  strings.ToUpper(m[1]),
				Path:    m[2],
				Handler: relPath + "::" + currentHandler,
				File:    relPath,
			})
		}

		if m := djangoUrlRe.FindStringSubmatch(line); m != nil {
			endpoints = append(endpoints, schema.Endpoint{
				Method: "ANY",
				Path:   m[1],
				File:   relPath,
			})
		}

		if strings.HasPrefix(line, "def ") || strings.HasPrefix(line, "async def ") {
			parts := strings.SplitN(line, " ", 3)
			if len(parts) >= 2 {
				name := strings.TrimSuffix(parts[1], "(")
				name = strings.TrimSuffix(name, ":")
				currentHandler = name
			}
		}

		if strings.HasPrefix(line, "func ") {
			parts := strings.SplitN(line, " ", 3)
			if len(parts) >= 2 {
				name := strings.TrimSuffix(parts[1], "(")
				currentHandler = name
			}
		}
	}

	return endpoints, nil
}
