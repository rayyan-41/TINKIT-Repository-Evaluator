package adapters

import (
	"context"
	"fmt"
	"sync"
	"time"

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

			// The stage clock starts when the stage starts, not when the
			// scan does. Section 8's timeouts.per_stage_seconds is a budget
			// per stage; wrapping the whole run in one context made it a
			// total scan budget, so a single slow adapter consumed the
			// allowance of every adapter queued behind it -- and with
			// max_parallel_stages below the number of stages, the ones
			// waiting on the semaphore burned their budget doing nothing.
			stageCtx := ctx
			if opts.StageTimeout > 0 {
				var cancel context.CancelFunc
				stageCtx, cancel = context.WithTimeout(ctx, opts.StageTimeout)
				defer cancel()
			}

			started := time.Now()
			result, err := a.Run(stageCtx, repoPath, opts)
			if result != nil {
				result.Duration = time.Since(started)
			}
			if err != nil {
				errCh <- fmt.Errorf("adapter %s failed: %w", a.Name(), err)
				return
			}

			// A killed process reports whatever signal ended it. Say what
			// actually happened instead.
			if result != nil && stageCtx.Err() == context.DeadlineExceeded {
				result.Status = schema.StatusFailed
				result.Reason = fmt.Sprintf("timed out after %s (timeouts.per_stage_seconds)", opts.StageTimeout)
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
