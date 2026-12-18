package detector

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"zeusai/internal/core"
	"zeusai/internal/ports"
)

const checkTimeout = 5 * time.Second

type Result struct {
	Name   string
	State  core.ProviderState
	Models []string
}

type Detector struct {
	providers []ports.Provider
	store     ports.UsageStore
}

func New(providers []ports.Provider, store ports.UsageStore) *Detector {
	return &Detector{providers: providers, store: store}
}

func (d *Detector) Scan(ctx context.Context) ([]Result, error) {
	results := make([]Result, len(d.providers))
	var wg sync.WaitGroup
	for i, p := range d.providers {
		wg.Go(func() {
			results[i] = d.check(ctx, p)
		})
	}
	wg.Wait()

	for _, r := range results {
		if err := d.store.SetState(ctx, r.State); err != nil {
			return nil, err
		}
	}
	return results, nil
}

func (d *Detector) check(ctx context.Context, p ports.Provider) Result {
	version, err := detect(ctx, p)
	var models []string
	if lister, ok := p.(ports.ModelLister); ok && err == nil {
		models, err = listModels(ctx, lister)
	}

	state := core.ProviderState{
		Provider:  p.ID(),
		Status:    statusFor(err),
		Access:    core.AccessUnknown,
		Version:   version,
		CheckedAt: time.Now(),
	}

	if prev, err := d.store.State(ctx, p.ID()); err == nil {
		state.Access, state.Plan = prev.Access, prev.Plan
		if state.Status == core.StatusReady && prev.Status == core.StatusLimitReached && time.Now().Before(prev.ResetAt) {
			state.Status, state.ResetAt = core.StatusLimitReached, prev.ResetAt
		}
	}
	return Result{Name: p.Name(), State: state, Models: models}
}

func detect(ctx context.Context, p ports.Provider) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	return p.Detect(ctx)
}

func listModels(ctx context.Context, lister ports.ModelLister) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	models, err := lister.Models(ctx)
	if err == nil && len(models) == 0 {
		err = fmt.Errorf("no models: %w", core.ErrNotSignedIn)
	}
	return models, err
}

func statusFor(err error) core.Status {
	switch {
	case err == nil:
		return core.StatusReady
	case errors.Is(err, core.ErrNotFound):
		return core.StatusNotFound
	case errors.Is(err, core.ErrNotSignedIn):
		return core.StatusNotSignedIn
	case errors.Is(err, core.ErrInvalidKey):
		return core.StatusInvalidKey
	default:
		return core.StatusError
	}
}
