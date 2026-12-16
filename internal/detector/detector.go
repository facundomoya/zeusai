// Package detector finds which AI providers are available, checking all of them in parallel.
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

// checkTimeout bounds each provider check, so one slow tool never blocks startup.
const checkTimeout = 5 * time.Second

// Result is what the detector found for one provider. Models is set for
// providers that list the models the user can use.
type Result struct {
	Name   string
	State  core.ProviderState
	Models []string
}

// Detector checks providers and saves what it finds.
type Detector struct {
	providers []ports.Provider
	store     ports.UsageStore
}

// New returns a detector for the given providers.
func New(providers []ports.Provider, store ports.UsageStore) *Detector {
	return &Detector{providers: providers, store: store}
}

// Scan checks every provider in parallel, saves their states and returns them
// in the same order as the providers.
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
	// Access and plan come from the user, not from detection: keep them.
	if prev, err := d.store.State(ctx, p.ID()); err == nil {
		state.Access, state.Plan = prev.Access, prev.Plan
	}
	return Result{Name: p.Name(), State: state, Models: models}
}

func detect(ctx context.Context, p ports.Provider) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	return p.Detect(ctx)
}

// listModels gets the models a provider offers; with none, it cannot run tasks.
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
