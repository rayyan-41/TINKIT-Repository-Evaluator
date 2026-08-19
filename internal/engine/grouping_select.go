package engine

import (
	"github.com/rayyan-41/Tinkit/internal/schema"
)

// Grouping confidence thresholds. These turn a group distribution into the
// high/medium/low scale used everywhere else in the output, so that the
// fallback chain in §6.4 has something concrete to test against.
//
// The design is explicit that "what triggers sharding is structure, not size"
// (§6.4): a category with real structural signal gets grouped shards even when
// small, and a category without one falls back to pagination however large it
// is. So these thresholds look only at how evenly a strategy partitions the
// items — never at how many there are.
const (
	// A strategy that lands this share of items in a single group has not
	// really partitioned anything.
	degenerateGroupShare = 0.9
	// Below this share, the partition is considered a strong signal.
	confidentGroupShare = 0.6
)

// scoreGrouping rates how well a strategy partitioned a category.
func scoreGrouping(groupSizes []int, total int) schema.Confidence {
	if total == 0 || len(groupSizes) < 2 {
		return schema.ConfidenceLow
	}

	largest := 0
	for _, n := range groupSizes {
		if n > largest {
			largest = n
		}
	}

	share := float64(largest) / float64(total)
	switch {
	case share >= degenerateGroupShare:
		return schema.ConfidenceLow
	case share < confidentGroupShare:
		return schema.ConfidenceHigh
	default:
		return schema.ConfidenceMedium
	}
}

// clearsThreshold reports whether a scored grouping is good enough to use.
// §6.4: size_pagination is "the unconditional fallback when no structural
// signal clears the confidence threshold".
func clearsThreshold(c schema.Confidence) bool {
	return c == schema.ConfidenceHigh || c == schema.ConfidenceMedium
}

// SelectAPIGrouping applies the strategy preference order from design doc §6.4:
//
//  1. route_prefix, always attempted first, because URL structure is a signal
//     independent of how the code is laid out;
//  2. the strategy `check` recommended for this repo's code organization
//     (directory_prefix for domain_organized, filename_stem_cluster for
//     layer_organized -- the §7.4 table);
//  3. size_pagination, the unconditional fallback.
//
// Before this existed the orchestrator hardcoded route_prefix, so the entire
// §7.4 table and the structural classification that feeds it were dead code.
func SelectAPIGrouping(endpoints []schema.Endpoint, org schema.CodeOrganization) *GroupedResult {
	if result := tryGrouping(endpoints, schema.GroupByRoutePrefix); result != nil {
		return result
	}

	if recommended, ok := org.RecommendedGroupingStrategy["api"]; ok {
		if isStructuralStrategy(recommended) {
			if result := tryGrouping(endpoints, recommended); result != nil {
				return result
			}
		}
	}

	return GroupEndpoints(endpoints, schema.GroupBySizePagination)
}

// SelectCallGraphGrouping picks the strategy for the call graph. §6.4 requires
// call_graph reuse the API sharding logic rather than duplicating it, using the
// same domain labels -- but call-graph nodes have no route table, so the
// route_prefix tier does not apply and selection starts at the §7.4 table.
func SelectCallGraphGrouping(org schema.CodeOrganization) schema.GroupingStrategy {
	if recommended, ok := org.RecommendedGroupingStrategy["call_graph"]; ok {
		if isStructuralStrategy(recommended) {
			return recommended
		}
	}
	return schema.GroupBySizePagination
}

// tryGrouping applies a strategy and returns the result only if the resulting
// partition clears the confidence threshold. A nil return means "fall through
// to the next tier".
func tryGrouping(endpoints []schema.Endpoint, strategy schema.GroupingStrategy) *GroupedResult {
	if len(endpoints) == 0 {
		return nil
	}

	result := GroupEndpoints(endpoints, strategy)
	if result == nil || result.Index == nil {
		return nil
	}

	sizes := make([]int, 0, len(result.Index.Shards))
	for _, s := range result.Index.Shards {
		sizes = append(sizes, s.Count)
	}

	confidence := scoreGrouping(sizes, len(endpoints))
	if !clearsThreshold(confidence) {
		return nil
	}

	result.Index.GroupingConfidence = string(confidence)
	return result
}

func isStructuralStrategy(s schema.GroupingStrategy) bool {
	return s == schema.GroupByRoutePrefix ||
		s == schema.GroupByDirectoryPrefix ||
		s == schema.GroupByFilenameStem
}
