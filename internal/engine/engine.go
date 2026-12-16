// Package engine runs the task pipeline: classify, recall, route, confirm, run, record.
// For now it runs a task with a given provider and records it; the other
// steps arrive with their phases.
package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"zeusai/internal/core"
	"zeusai/internal/ports"
)

// Engine runs tasks and records each one.
type Engine struct {
	memory ports.MemoryStore
}

// New returns an engine that records tasks in memory.
func New(memory ports.MemoryStore) Engine {
	return Engine{memory: memory}
}

// Run runs the prompt with the provider in the project folder dir, writes the
// answer to out and records the task, whatever its outcome.
func (e Engine) Run(ctx context.Context, dir, prompt string, p ports.Provider, runner ports.Runner, out io.Writer) error {
	projectID, err := e.memory.ProjectID(ctx, dir)
	if err != nil {
		return err
	}

	start := time.Now()
	runErr := runner.Run(ctx, prompt, out)

	event := core.Event{
		ProjectID: projectID,
		CreatedAt: start,
		Prompt:    prompt,
		Provider:  p.ID(),
		Outcome:   outcomeOf(ctx, runErr),
		Duration:  time.Since(start),
	}
	// A cancelled task is still recorded, so saving must not use the cancelled context.
	if _, err := e.memory.AddEvent(context.WithoutCancel(ctx), event); err != nil {
		return errors.Join(runErr, fmt.Errorf("record task: %w", err))
	}
	return runErr
}

func outcomeOf(ctx context.Context, err error) core.Outcome {
	switch {
	case err == nil:
		return core.OutcomeOK
	case ctx.Err() != nil:
		return core.OutcomeCancelled
	default:
		return core.OutcomeFailed
	}
}
