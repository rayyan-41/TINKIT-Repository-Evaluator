package adapters

import (
	"context"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

type mockAdapter struct {
	name       string
	category   string
	applicable bool
	result     *CategoryResult
	err        error
}

func (m *mockAdapter) Name() string     { return m.name }
func (m *mockAdapter) Category() string { return m.category }
func (m *mockAdapter) IsApplicable(check *schema.TinkitCheck) bool {
	return m.applicable
}
func (m *mockAdapter) Run(ctx context.Context, repoPath string, opts RunOptions) (*CategoryResult, error) {
	return m.result, m.err
}

func TestRegistry_GetApplicable(t *testing.T) {
	registry := NewRegistry([]Adapter{
		&mockAdapter{name: "a1", category: "security", applicable: true},
		&mockAdapter{name: "a2", category: "db", applicable: false},
	})

	check := &schema.TinkitCheck{}
	applicable := registry.GetApplicable(check)
	if len(applicable) != 1 {
		t.Errorf("expected 1 applicable, got %d", len(applicable))
	}
}

func TestRegistry_RunAll(t *testing.T) {
	registry := NewRegistry([]Adapter{
		&mockAdapter{
			name:       "git",
			category:   "git_history",
			applicable: true,
			result:     &CategoryResult{Category: "git_history", Status: schema.StatusSucceeded},
		},
	})

	check := &schema.TinkitCheck{}
	ctx := context.Background()
	results, err := registry.RunAll(ctx, check, ".", RunOptions{}, 4)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if results["git_history"] == nil {
		t.Error("expected git_history result")
	}
}

func TestRegistry_RunAll_Failure(t *testing.T) {
	registry := NewRegistry([]Adapter{
		&mockAdapter{
			name:       "failing",
			category:   "security",
			applicable: true,
			err:        context.DeadlineExceeded,
		},
	})

	check := &schema.TinkitCheck{}
	ctx := context.Background()
	_, err := registry.RunAll(ctx, check, ".", RunOptions{}, 4)
	if err == nil {
		t.Error("expected error from failing adapter")
	}
}
