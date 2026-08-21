package engine

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/rayyan-41/Tinkit/internal/pathfilter"
	"github.com/rayyan-41/Tinkit/internal/schema"
)

const defaultShardSize = 100

type GroupedResult struct {
	Index  *schema.APIIndex
	Shards map[string]*schema.APIShard
}

func GroupEndpoints(endpoints []schema.Endpoint, strategy schema.GroupingStrategy) *GroupedResult {
	switch strategy {
	case schema.GroupByRoutePrefix:
		return groupByRoutePrefix(endpoints)
	case schema.GroupByDirectoryPrefix:
		return groupByDirectoryPrefix(endpoints)
	case schema.GroupByFilenameStem:
		return groupByFilenameStem(endpoints)
	default:
		return groupBySizePagination(endpoints)
	}
}

func groupByRoutePrefix(endpoints []schema.Endpoint) *GroupedResult {
	groups := make(map[string][]schema.Endpoint)
	for _, ep := range endpoints {
		prefix := extractRoutePrefix(ep.Path)
		groups[prefix] = append(groups[prefix], ep)
	}

	return buildGroupedResult("route_prefix", "", endpoints, groups)
}

func extractRoutePrefix(path string) string {
	path = strings.TrimPrefix(path, "/")
	parts := strings.SplitN(path, "/", 2)
	if len(parts) >= 2 {
		return parts[0]
	}
	return "root"
}

func groupByDirectoryPrefix(endpoints []schema.Endpoint) *GroupedResult {
	groups := make(map[string][]schema.Endpoint)
	for _, ep := range endpoints {
		groups[topLevelDir(ep.File)] = append(groups[topLevelDir(ep.File)], ep)
	}

	return buildGroupedResult("directory_prefix", "", endpoints, groups)
}

func groupByFilenameStem(endpoints []schema.Endpoint) *GroupedResult {
	groups := make(map[string][]schema.Endpoint)
	for _, ep := range endpoints {
		stem := extractStem(ep.File)
		if stem == "" {
			stem = "other"
		}
		groups[stem] = append(groups[stem], ep)
	}

	return buildGroupedResult("filename_stem_cluster", "", endpoints, groups)
}

func groupBySizePagination(endpoints []schema.Endpoint) *GroupedResult {
	groups := make(map[string][]schema.Endpoint)
	for i, ep := range endpoints {
		page := i / defaultShardSize
		name := fmt.Sprintf("shard-%04d", page+1)
		groups[name] = append(groups[name], ep)
	}

	return buildGroupedResult("size_pagination", string(schema.ConfidenceLow), endpoints, groups)
}

// buildGroupedResult assembles the index and shard files for one grouping
// attempt. A non-empty confidence forces that value; otherwise it is derived
// from how evenly the strategy partitioned the category (see scoreGrouping).
func buildGroupedResult(groupedBy, confidence string, allEndpoints []schema.Endpoint, groups map[string][]schema.Endpoint) *GroupedResult {
	shardNames := make([]string, 0, len(groups))
	for name := range groups {
		shardNames = append(shardNames, name)
	}
	sort.Strings(shardNames)

	shards := make(map[string]*schema.APIShard)
	indexShards := make([]schema.APIShardRef, 0, len(shardNames))

	for _, name := range shardNames {
		eps := groups[name]
		paginated := paginateGroup(name, eps)

		for pagName, pagEps := range paginated {
			shards[pagName] = &schema.APIShard{
				TinkitSchemaVersion: schema.TinkitSchemaVersion,
				Shard:               pagName,
				Endpoints:           pagEps,
			}
			indexShards = append(indexShards, schema.APIShardRef{
				Name:  pagName,
				Count: len(pagEps),
				Path:  fmt.Sprintf("shards/%s.json", pagName),
			})
		}
	}

	sort.Slice(indexShards, func(i, j int) bool {
		return indexShards[i].Name < indexShards[j].Name
	})

	if confidence == "" {
		sizes := make([]int, 0, len(indexShards))
		for _, s := range indexShards {
			sizes = append(sizes, s.Count)
		}
		confidence = string(scoreGrouping(sizes, len(allEndpoints)))
	}

	return &GroupedResult{
		Index: &schema.APIIndex{
			TinkitSchemaVersion: schema.TinkitSchemaVersion,
			Category:            "api",
			GroupedBy:           groupedBy,
			GroupingConfidence:  confidence,
			TotalEndpoints:      len(allEndpoints),
			Shards:              indexShards,
		},
		Shards: shards,
	}
}

func paginateGroup(name string, endpoints []schema.Endpoint) map[string][]schema.Endpoint {
	if len(endpoints) <= defaultShardSize {
		return map[string][]schema.Endpoint{name: endpoints}
	}

	result := make(map[string][]schema.Endpoint)
	for i := 0; i < len(endpoints); i += defaultShardSize {
		end := i + defaultShardSize
		if end > len(endpoints) {
			end = len(endpoints)
		}
		pageName := fmt.Sprintf("%s-%04d", name, (i/defaultShardSize)+1)
		result[pageName] = endpoints[i:end]
	}
	return result
}

func GroupFindings(findings []schema.Finding, strategy schema.GroupingStrategy) map[string][]schema.Finding {
	switch strategy {
	case schema.GroupByDirectoryPrefix:
		return groupFindingsByDirectory(findings)
	case schema.GroupByFilenameStem:
		return groupFindingsByStem(findings)
	default:
		return groupFindingsByPagination(findings)
	}
}

func groupFindingsByDirectory(findings []schema.Finding) map[string][]schema.Finding {
	groups := make(map[string][]schema.Finding)
	for _, f := range findings {
		groups[topLevelDir(f.File)] = append(groups[topLevelDir(f.File)], f)
	}
	return groups
}

// topLevelDir returns the first path segment of a file's directory, normalized
// so that backslash-separated paths captured on Windows group identically to
// forward-slash paths captured on Linux.
func topLevelDir(file string) string {
	dir := path.Dir(pathfilter.Slash(file))
	if dir == "." || dir == "" || dir == "/" {
		return "other"
	}
	parts := strings.Split(strings.TrimPrefix(dir, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		return "other"
	}
	return parts[0]
}

func groupFindingsByStem(findings []schema.Finding) map[string][]schema.Finding {
	groups := make(map[string][]schema.Finding)
	for _, f := range findings {
		stem := extractStem(f.File)
		if stem == "" {
			stem = "other"
		}
		groups[stem] = append(groups[stem], f)
	}
	return groups
}

func groupFindingsByPagination(findings []schema.Finding) map[string][]schema.Finding {
	groups := make(map[string][]schema.Finding)
	for i, f := range findings {
		page := i / defaultShardSize
		name := fmt.Sprintf("shard-%04d", page+1)
		groups[name] = append(groups[name], f)
	}
	return groups
}
