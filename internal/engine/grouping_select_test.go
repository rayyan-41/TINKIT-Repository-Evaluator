package engine

import (
	"testing"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

func org(style schema.CodeOrgStyle, api schema.GroupingStrategy) schema.CodeOrganization {
	return schema.CodeOrganization{
		Style: style,
		RecommendedGroupingStrategy: map[string]schema.GroupingStrategy{
			"api":        api,
			"call_graph": api,
		},
	}
}

func ep(method, path, file string) schema.Endpoint {
	return schema.Endpoint{Method: method, Path: path, File: file, Handler: file + "::h"}
}

// §6.4: route_prefix is attempted first and wins whenever the URL structure
// actually partitions the endpoints, regardless of code layout.
func TestSelectAPIGrouping_PrefersRoutePrefix(t *testing.T) {
	endpoints := []schema.Endpoint{
		ep("POST", "/auth/login", "controllers/auth_controller.py"),
		ep("GET", "/auth/me", "controllers/auth_controller.py"),
		ep("POST", "/payments/charge", "controllers/payment_controller.py"),
		ep("GET", "/payments/history", "controllers/payment_controller.py"),
	}

	// Even with a layer_organized repo, the route table wins.
	got := SelectAPIGrouping(endpoints, org(schema.StyleLayerOrganized, schema.GroupByFilenameStem))
	if got.Index.GroupedBy != "route_prefix" {
		t.Fatalf("expected route_prefix, got %s", got.Index.GroupedBy)
	}
	if len(got.Index.Shards) != 2 {
		t.Fatalf("expected 2 shards, got %d: %+v", len(got.Index.Shards), got.Index.Shards)
	}
	if _, ok := got.Shards["auth"]; !ok {
		t.Errorf("expected an auth shard, got %v", got.Shards)
	}
}

// When every endpoint shares one route prefix the route table carries no
// signal, so selection falls through to the §7.4 recommendation.
func TestSelectAPIGrouping_FallsBackToDirectoryPrefix(t *testing.T) {
	endpoints := []schema.Endpoint{
		ep("GET", "/api/users", "users/routes.py"),
		ep("POST", "/api/users", "users/routes.py"),
		ep("GET", "/api/orders", "orders/routes.py"),
		ep("POST", "/api/orders", "orders/routes.py"),
	}

	got := SelectAPIGrouping(endpoints, org(schema.StyleDomainOrganized, schema.GroupByDirectoryPrefix))
	if got.Index.GroupedBy != "directory_prefix" {
		t.Fatalf("expected directory_prefix fallback, got %s", got.Index.GroupedBy)
	}
	if _, ok := got.Shards["users"]; !ok {
		t.Errorf("expected a users shard, got %v", got.Shards)
	}
	if _, ok := got.Shards["orders"]; !ok {
		t.Errorf("expected an orders shard, got %v", got.Shards)
	}
}

// The layer_organized case from §7.3: one domain scattered across
// controllers/, services/ and models/ is reconstructed by filename stem.
func TestSelectAPIGrouping_FallsBackToFilenameStem(t *testing.T) {
	endpoints := []schema.Endpoint{
		ep("POST", "/api/a", "controllers/auth_controller.py"),
		ep("GET", "/api/b", "services/auth_service.py"),
		ep("GET", "/api/c", "controllers/payment_controller.py"),
		ep("GET", "/api/d", "services/payment_service.py"),
	}

	got := SelectAPIGrouping(endpoints, org(schema.StyleLayerOrganized, schema.GroupByFilenameStem))
	if got.Index.GroupedBy != "filename_stem_cluster" {
		t.Fatalf("expected filename_stem_cluster fallback, got %s", got.Index.GroupedBy)
	}
}

// §6.4: size_pagination is the unconditional fallback when no structural
// signal clears the threshold.
func TestSelectAPIGrouping_FallsBackToPagination(t *testing.T) {
	endpoints := []schema.Endpoint{
		ep("GET", "/api/a", "app.py"),
		ep("GET", "/api/b", "app.py"),
		ep("GET", "/api/c", "app.py"),
	}

	got := SelectAPIGrouping(endpoints, org(schema.StyleFlat, schema.GroupBySizePagination))
	if got.Index.GroupedBy != "size_pagination" {
		t.Fatalf("expected size_pagination fallback, got %s", got.Index.GroupedBy)
	}
	if got.Index.GroupingConfidence != string(schema.ConfidenceLow) {
		t.Errorf("pagination should report low confidence, got %s", got.Index.GroupingConfidence)
	}
	if _, ok := got.Shards["shard-0001"]; !ok {
		t.Errorf("expected shard-0001, got %v", got.Shards)
	}
}

// A degenerate partition -- nearly everything in one bucket -- must not be
// accepted just because it produced more than one group.
func TestSelectAPIGrouping_RejectsDegeneratePartition(t *testing.T) {
	var endpoints []schema.Endpoint
	for i := 0; i < 19; i++ {
		endpoints = append(endpoints, ep("GET", "/api/thing", "app.py"))
	}
	endpoints = append(endpoints, ep("GET", "/other/thing", "app.py"))

	got := SelectAPIGrouping(endpoints, org(schema.StyleFlat, schema.GroupBySizePagination))
	if got.Index.GroupedBy != "size_pagination" {
		t.Fatalf("expected 95%%-in-one-group to be rejected, got %s", got.Index.GroupedBy)
	}
}

// §6.4 is explicit that structure, not size, triggers sharding: a small
// category with real signal still gets grouped shards.
func TestSelectAPIGrouping_SmallButStructuredStillGroups(t *testing.T) {
	endpoints := []schema.Endpoint{
		ep("POST", "/auth/login", "auth/routes.py"),
		ep("GET", "/payments/list", "payments/routes.py"),
	}

	got := SelectAPIGrouping(endpoints, org(schema.StyleDomainOrganized, schema.GroupByDirectoryPrefix))
	if got.Index.GroupedBy != "route_prefix" {
		t.Fatalf("expected route_prefix on 2 well-separated endpoints, got %s", got.Index.GroupedBy)
	}
	if len(got.Index.Shards) != 2 {
		t.Errorf("expected 2 shards, got %d", len(got.Index.Shards))
	}
}

func TestSelectCallGraphGrouping(t *testing.T) {
	if got := SelectCallGraphGrouping(org(schema.StyleLayerOrganized, schema.GroupByFilenameStem)); got != schema.GroupByFilenameStem {
		t.Errorf("expected filename_stem_cluster, got %s", got)
	}
	if got := SelectCallGraphGrouping(org(schema.StyleFlat, schema.GroupBySizePagination)); got != schema.GroupBySizePagination {
		t.Errorf("expected size_pagination, got %s", got)
	}
	if got := SelectCallGraphGrouping(schema.CodeOrganization{}); got != schema.GroupBySizePagination {
		t.Errorf("expected size_pagination with no recommendation, got %s", got)
	}
}

// Grouping must not depend on the host path separator, or the same repo
// shards differently on Windows and Linux and the §2.1 determinism guarantee
// fails across platforms.
func TestTopLevelDir_NormalizesSeparators(t *testing.T) {
	cases := map[string]string{
		"auth/routes.py":          "auth",
		`auth\routes.py`:          "auth",
		"src/auth/routes.py":      "src",
		`src\auth\routes.py`:      "src",
		"main.py":                 "other",
		"":                        "other",
	}
	for in, want := range cases {
		if got := topLevelDir(in); got != want {
			t.Errorf("topLevelDir(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestScoreGrouping(t *testing.T) {
	if got := scoreGrouping([]int{10}, 10); got != schema.ConfidenceLow {
		t.Errorf("single group should be low, got %s", got)
	}
	if got := scoreGrouping([]int{19, 1}, 20); got != schema.ConfidenceLow {
		t.Errorf("95%% in one group should be low, got %s", got)
	}
	if got := scoreGrouping([]int{5, 5}, 10); got != schema.ConfidenceHigh {
		t.Errorf("even split should be high, got %s", got)
	}
	if got := scoreGrouping([]int{7, 3}, 10); got != schema.ConfidenceMedium {
		t.Errorf("70/30 split should be medium, got %s", got)
	}
	if got := scoreGrouping(nil, 0); got != schema.ConfidenceLow {
		t.Errorf("empty should be low, got %s", got)
	}
}
