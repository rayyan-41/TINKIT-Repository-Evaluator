package adapters

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/pathfilter"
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
	return ok && entry.Status.ShouldRun()
}

func (a *APIExtractAdapter) Run(ctx context.Context, repoPath string, opts RunOptions) (*CategoryResult, error) {
	endpoints, err := extractEndpoints(repoPath, pathfilter.NewExcluder(opts.ExcludePatterns))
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
	// Decorator-style routes in Python. Matching any decorated object rather
	// than "app" specifically is what catches FastAPI's idiomatic APIRouter
	// pattern (@router.post(...)) -- the project's own fixture-python-fastapi
	// uses it, and every one of its endpoints was previously missed.
	fastapiRouteRe = regexp.MustCompile(`@\w+\.(get|post|put|delete|patch)\(\s*["']([^"']+)["']`)
	flaskRouteRe   = regexp.MustCompile(`@\w+\.route\(\s*["']([^"']+)["'].*methods\s*=\s*\[["'](\w+)["']\]`)
	djangoUrlRe    = regexp.MustCompile(`path\(\s*["']([^"']+)["']`)
	expressRouteRe = regexp.MustCompile(`\b(?:app|router)\.(get|post|put|delete|patch)\(\s*["']([^"']+)["']`)
	// The path is optional: @GetMapping and @GetMapping("") both name the
	// controller's base path, and requiring an argument dropped those endpoints
	// entirely. `value =` and `path =` are the two spellings Spring accepts for
	// the same attribute.
	springMappingRe = regexp.MustCompile(`@(Get|Post|Put|Delete|Patch|Request)Mapping\b(?:\(\s*(?:(?:value|path)\s*=\s*)?["']([^"']*)["'])?`)
	// A class-level @RequestMapping is a base path, not an endpoint.
	javaClassRe = regexp.MustCompile(`^\s*(?:public\s+|final\s+|abstract\s+)*class\s+(\w+)`)
	// Java method declarations, for the handler name. The return type may be
	// generic and dotted, e.g. `public List<User> findByEmail(`.
	javaMethodRe = regexp.MustCompile(`^\s*(?:public|protected|private)\s+(?:static\s+|final\s+)*[\w<>\[\],.\s]+?\s+(\w+)\s*\(`)
	railsRouteRe = regexp.MustCompile(`^\s+(get|post|put|delete|patch)\s+["']([^"']+)["']`)
	// NestJS method-level decorators: @Get(), @Post(':id'), @All(), etc.
	// Bare decorators like @Get() (no argument) have no path group — they
	// serve the controller's base path only. `:id` path parameters pass
	// through as-is, matching how Spring handles `/{id}`.
	nestMethodRe = regexp.MustCompile(`^\s*@(Get|Post|Put|Delete|Patch|Options|Head|All)\((?:["']([^"']*)["'])?\)`)
	// NestJS class-level @Controller('base') sets the prefix for every
	// method inside the class.
	nestControllerRe = regexp.MustCompile(`^\s*@Controller\((?:["']([^"']*)["'])?\)`)
	// TypeScript method declarations for NestJS back-fill. The pattern
	// requires a plain identifier followed by `(`, so it matches
	// `findAll()`, `async findOne(@Param() id: string) {}`, etc. but not
	// decorator lines like `@Get()` (which start with `@`).
	nestTSMethodRe = regexp.MustCompile(`^\s*(?:async\s+)?(\w+)\s*\(`)
)

// routeExtractorsFor returns the patterns that apply to a given source file.
//
// Every pattern used to be run against every file. A Python decorator like
// @app.post("/auth/login") matches both the FastAPI and the Express pattern,
// so each such route was counted twice -- inflating total_endpoints and
// duplicating entries inside the shards.
func routeExtractorsFor(ext string) []string {
	switch ext {
	case ".py":
		return []string{"fastapi", "flask", "django"}
	case ".js":
		return []string{"express"}
	case ".ts":
		return []string{"express", "nest"}
	case ".java":
		return []string{"spring"}
	case ".rb":
		return []string{"rails"}
	}
	return nil
}

func appliesTo(kinds []string, kind string) bool {
	for _, k := range kinds {
		if k == kind {
			return true
		}
	}
	return false
}

func extractEndpoints(repoPath string, excluder *pathfilter.Excluder) ([]schema.Endpoint, error) {
	var endpoints []schema.Endpoint

	err := filepath.Walk(repoPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}

		rel, relErr := filepath.Rel(repoPath, path)
		if relErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)

		if info.IsDir() {
			if rel != "." && (pathfilter.SkipDir(path) || excluder.Matches(rel)) {
				return filepath.SkipDir
			}
			return nil
		}
		if excluder.Matches(rel) {
			return nil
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
	// Paths in the output are compared and grouped across platforms, so they
	// are normalized to forward slashes rather than the host separator.
	relPath = filepath.ToSlash(relPath)

	kinds := routeExtractorsFor(strings.ToLower(filepath.Ext(path)))
	if len(kinds) == 0 {
		return nil, nil
	}

	var endpoints []schema.Endpoint
	var currentHandler string

	// Spring splits one route across two places: a class-level
	// @RequestMapping("/orders") and a method-level @GetMapping("/{id}"). Read
	// separately, the class annotation looks like an endpoint with the invented
	// method "REQUEST", and every method's path is reported without the prefix
	// it actually serves under -- so an /orders/{id} route was published twice,
	// as "/orders" and as "/{id}", and neither was a real path.
	var springBase string
	var pendingRequestMapping string
	havePendingRequestMapping := false

	// NestJS splits a route across a class-level @Controller("base") and a
	// method-level @Get("path"). The @Controller decorator precedes the
	// class keyword, so its path is held in nestBase until the class
	// declaration consumes it.
	var nestBase string

	scanner := bufio.NewScanner(f)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := scanner.Text()

		if m := fastapiRouteRe.FindStringSubmatch(line); appliesTo(kinds, "fastapi") && m != nil {
			endpoints = append(endpoints, schema.Endpoint{
				Method:  strings.ToUpper(m[1]),
				Path:    m[2],
				Handler: relPath + "::" + currentHandler,
				File:    relPath,
			})
		}

		if m := flaskRouteRe.FindStringSubmatch(line); appliesTo(kinds, "flask") && m != nil {
			endpoints = append(endpoints, schema.Endpoint{
				Method:  strings.ToUpper(m[2]),
				Path:    m[1],
				Handler: relPath + "::" + currentHandler,
				File:    relPath,
			})
		}

		if m := expressRouteRe.FindStringSubmatch(line); appliesTo(kinds, "express") && m != nil {
			endpoints = append(endpoints, schema.Endpoint{
				Method:  strings.ToUpper(m[1]),
				Path:    m[2],
				Handler: relPath + "::" + currentHandler,
				File:    relPath,
			})
		}

		// In NestJS, the @Controller decorator precedes the class keyword,
		// so its path is captured first and consumed by the class
		// declaration that follows — the opposite order from Spring, where
		// @RequestMapping comes after the class line.
		if appliesTo(kinds, "nest") {
			if m := nestControllerRe.FindStringSubmatch(line); m != nil {
				nestBase = m[1]
			}
		}

		if appliesTo(kinds, "spring") {
			if m := javaClassRe.FindStringSubmatch(line); m != nil {
				// The @RequestMapping immediately above a class declaration is
				// that class's base path.
				if havePendingRequestMapping {
					springBase = pendingRequestMapping
					havePendingRequestMapping = false
				}
			} else if m := javaMethodRe.FindStringSubmatch(line); m != nil {
				currentHandler = m[1]
				// The annotations precede the method, so any endpoint recorded
				// since the last declaration belongs to this one.
				for i := len(endpoints) - 1; i >= 0; i-- {
					if endpoints[i].File != relPath || strings.Contains(endpoints[i].Handler, "::") {
						break
					}
					endpoints[i].Handler = relPath + "::" + m[1]
				}
				// A @RequestMapping above a method with no HTTP verb of its own
				// answers every verb.
				if havePendingRequestMapping {
					endpoints = append(endpoints, schema.Endpoint{
						Method:  "ANY",
						Path:    springPath(springBase, pendingRequestMapping),
						Handler: relPath + "::" + m[1],
						File:    relPath,
					})
					havePendingRequestMapping = false
				}
			}

			if m := springMappingRe.FindStringSubmatch(line); m != nil {
				if m[1] == "Request" {
					// Held until the next declaration tells us whether it is a
					// class base path or a method route.
					pendingRequestMapping = m[2]
					havePendingRequestMapping = true
				} else {
					endpoints = append(endpoints, schema.Endpoint{
						Method:  strings.ToUpper(m[1]),
						Path:    springPath(springBase, m[2]),
						Handler: relPath,
						File:    relPath,
					})
				}
			}
		}

		// NestJS method decorators (@Get, @Post, etc.) precede the method
		// declaration. The endpoint is emitted immediately with a temporary
		// handler, then the method declaration below back-fills the real
		// name — the same trick Spring uses.
		if appliesTo(kinds, "nest") {
			if m := nestMethodRe.FindStringSubmatch(line); m != nil {
				// @All has no single HTTP verb; emit ANY, the same
				// convention springMappingRe uses for a bare
				// @RequestMapping and djangoUrlRe uses for path(...).
				method := strings.ToUpper(m[1])
				if m[1] == "All" {
					method = "ANY"
				}
				// NestJS routes always serve from root. The
				// @Controller base path and the @Get method path are
				// joined, then prefixed with "/" if not already
				// present, because @Controller('users') names a
				// relative prefix but the wire path is /users.
				joined := springPath(nestBase, m[2])
				if !strings.HasPrefix(joined, "/") {
					joined = "/" + joined
				}
				endpoints = append(endpoints, schema.Endpoint{
					Method:  method,
					Path:    joined,
					Handler: relPath,
					File:    relPath,
				})
			}
		}

		// NestJS: TypeScript method declarations look like
		// `findAll() {}` or `findOne(@Param() id: string) {}`.
		// The closing paren is followed by a colon or brace.
		if appliesTo(kinds, "nest") {
			if m := nestTSMethodRe.FindStringSubmatch(line); m != nil {
				for i := len(endpoints) - 1; i >= 0; i-- {
					if endpoints[i].File != relPath || strings.Contains(endpoints[i].Handler, "::") {
						break
					}
					endpoints[i].Handler = relPath + "::" + m[1]
				}
			}
		}

		if m := railsRouteRe.FindStringSubmatch(line); appliesTo(kinds, "rails") && m != nil {
			endpoints = append(endpoints, schema.Endpoint{
				Method:  strings.ToUpper(m[1]),
				Path:    m[2],
				Handler: relPath + "::" + currentHandler,
				File:    relPath,
			})
		}

		if m := djangoUrlRe.FindStringSubmatch(line); appliesTo(kinds, "django") && m != nil {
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

// springPath joins a controller's class-level base path with a method's own.
func springPath(base, path string) string {
	base = strings.TrimSuffix(base, "/")
	switch {
	case path == "" || path == "/":
		if base == "" {
			return "/"
		}
		return base
	case base == "":
		return path
	case strings.HasPrefix(path, "/"):
		return base + path
	default:
		return base + "/" + path
	}
}
