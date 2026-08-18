package adapters

import (
	"context"
	"fmt"
	"sync"

	"github.com/rayyan-41/Tinkit/internal/schema"
)

type Registry struct {
	adapters []Adapter
}

func NewRegistry(adapters []Adapter) *Registry {
	return &Registry{adapters: adapters}
}

func (r *Registry) GetApplicable(check *schema.TinkitCheck) []Adapter {
	var applicable []Adapter
	for _, a := range r.adapters {
		if a.IsApplicable(check) {
			applicable = append(applicable, a)
		}
	}
	return applicable
}

func (r *Registry) RunAll(ctx context.Context, check *schema.TinkitCheck, repoPath string, opts RunOptions, maxParallel int) (map[string]*CategoryResult, error) {
	applicable := r.GetApplicable(check)

	results := make(map[string]*CategoryResult)
	var mu sync.Mutex
	var wg sync.WaitGroup
	errCh := make(chan error, len(applicable))

	sem := make(chan struct{}, maxParallel)

	for _, adapter := range applicable {
		wg.Add(1)
		go func(a Adapter) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			result, err := a.Run(ctx, repoPath, opts)
			if err != nil {
				errCh <- fmt.Errorf("adapter %s failed: %w", a.Name(), err)
				return
			}

			mu.Lock()
			results[a.Category()] = result
			mu.Unlock()
		}(adapter)
	}

	wg.Wait()
	close(errCh)

	for err := range errCh {
		return nil, err
	}

	return results, nil
}
