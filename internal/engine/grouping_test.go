package engine

import (
	"testing"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

func TestGroupByRoutePrefix(t *testing.T) {
	endpoints := []schema.Endpoint{
		{Method: "POST", Path: "/auth/login", File: "src/auth.py"},
		{Method: "GET", Path: "/auth/me", File: "src/auth.py"},
		{Method: "GET", Path: "/users/1", File: "src/users.py"},
		{Method: "POST", Path: "/payments/charge", File: "src/payments.py"},
	}

	result := GroupEndpoints(endpoints, schema.GroupByRoutePrefix)
	if result.Index == nil {
		t.Fatal("expected index")
	}
	if result.Index.GroupedBy != "route_prefix" {
		t.Errorf("expected route_prefix, got %s", result.Index.GroupedBy)
	}
	if result.Index.TotalEndpoints != 4 {
		t.Errorf("expected 4 endpoints, got %d", result.Index.TotalEndpoints)
	}

	if _, ok := result.Shards["auth"]; !ok {
		t.Error("expected auth shard")
	}
	if _, ok := result.Shards["users"]; !ok {
		t.Error("expected users shard")
	}
	if _, ok := result.Shards["payments"]; !ok {
		t.Error("expected payments shard")
	}

	if len(result.Shards["auth"].Endpoints) != 2 {
		t.Errorf("expected 2 auth endpoints, got %d", len(result.Shards["auth"].Endpoints))
	}
}

func TestGroupByDirectoryPrefix(t *testing.T) {
	endpoints := []schema.Endpoint{
		{Method: "GET", Path: "/a", File: "auth/handler.py"},
		{Method: "GET", Path: "/b", File: "payments/handler.py"},
		{Method: "GET", Path: "/c", File: "auth/login.py"},
	}

	result := GroupEndpoints(endpoints, schema.GroupByDirectoryPrefix)
	if result.Index.GroupedBy != "directory_prefix" {
		t.Errorf("expected directory_prefix, got %s", result.Index.GroupedBy)
	}

	if _, ok := result.Shards["auth"]; !ok {
		t.Error("expected auth shard")
	}
	if _, ok := result.Shards["payments"]; !ok {
		t.Error("expected payments shard")
	}
}

func TestGroupByFilenameStem(t *testing.T) {
	endpoints := []schema.Endpoint{
		{Method: "GET", Path: "/a", File: "controllers/auth_controller.py"},
		{Method: "GET", Path: "/b", File: "services/auth_service.py"},
		{Method: "GET", Path: "/c", File: "controllers/user_controller.py"},
	}

	result := GroupEndpoints(endpoints, schema.GroupByFilenameStem)
	if result.Index.GroupedBy != "filename_stem_cluster" {
		t.Errorf("expected filename_stem_cluster, got %s", result.Index.GroupedBy)
	}

	if _, ok := result.Shards["auth"]; !ok {
		t.Error("expected auth stem cluster")
	}
	if _, ok := result.Shards["user"]; !ok {
		t.Error("expected user stem cluster")
	}
}

func TestGroupBySizePagination(t *testing.T) {
	endpoints := make([]schema.Endpoint, 250)
	for i := range endpoints {
		endpoints[i] = schema.Endpoint{Method: "GET", Path: "/ep", File: "app.py"}
	}

	result := GroupEndpoints(endpoints, schema.GroupBySizePagination)
	if result.Index.GroupedBy != "size_pagination" {
		t.Errorf("expected size_pagination, got %s", result.Index.GroupedBy)
	}

	if len(result.Shards) != 3 {
		t.Errorf("expected 3 shards for 250 endpoints, got %d", len(result.Shards))
	}
}

func TestTierComposition(t *testing.T) {
	endpoints := make([]schema.Endpoint, 150)
	for i := range endpoints {
		endpoints[i] = schema.Endpoint{Method: "GET", Path: "/auth/ep", File: "auth.py"}
	}

	result := GroupEndpoints(endpoints, schema.GroupByRoutePrefix)

	foundPaginated := false
	for name := range result.Shards {
		if name != "auth" {
			foundPaginated = true
		}
	}
	if !foundPaginated {
		t.Error("expected paginated shard for large group")
	}
}

func TestExtractRoutePrefix(t *testing.T) {
	tests := []struct {
		path     string
		expected string
	}{
		{"/auth/login", "auth"},
		{"/users/1", "users"},
		{"/", "root"},
		{"", "root"},
	}

	for _, tt := range tests {
		got := extractRoutePrefix(tt.path)
		if got != tt.expected {
			t.Errorf("extractRoutePrefix(%q) = %q, want %q", tt.path, got, tt.expected)
		}
	}
}

func TestGroupFindings(t *testing.T) {
	findings := []schema.Finding{
		{ID: "1", File: "src/auth/login.py", Severity: "high"},
		{ID: "2", File: "src/payments/charge.py", Severity: "medium"},
		{ID: "3", File: "src/auth/signup.py", Severity: "low"},
	}

	groups := GroupFindings(findings, schema.GroupByDirectoryPrefix)
	if len(groups["src"]) != 3 {
		t.Errorf("expected 3 findings in src group, got %d", len(groups["src"]))
	}
}
