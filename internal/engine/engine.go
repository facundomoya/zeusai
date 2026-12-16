// Package engine runs the task pipeline: classify, recall, route, run, record.
// Recall arrives with memory. Plan and Run are apart so the screen can let the
// user pick another AI in between.
package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"zeusai/internal/classifier"
	"zeusai/internal/core"
	"zeusai/internal/ports"
	"zeusai/internal/router"
)

// Engine plans and runs tasks in one project folder, and records each one.
type Engine struct {
	memory     ports.MemoryStore
	dir        string
	candidates []router.Candidate
	tasks      map[core.TaskType]core.Assignment
}

// New returns an engine for the project folder dir that runs each kind of
// task with the AI and model the user chose for it in tasks.
func New(memory ports.MemoryStore, dir string, candidates []router.Candidate, tasks map[core.TaskType]core.Assignment) *Engine {
	return &Engine{memory: memory, dir: dir, candidates: candidates, tasks: tasks}
}

// Plan is a classified prompt with its options, the one to run first.
type Plan struct {
	Prompt   string
	TaskType core.TaskType
	Options  []router.Option
}

// Plan classifies the prompt and ranks the candidates for it, putting first
// the AI and model chosen for this kind of task.
func (e *Engine) Plan(prompt string) Plan {
	task := classifier.Classify(prompt)
	options := router.Rank(task, e.candidates)
	chosen := slices.IndexFunc(options, func(o router.Option) bool { return o.Matches(e.tasks[task]) })
	if chosen > 0 {
		first := options[chosen]
		options = slices.Insert(slices.Delete(options, chosen, chosen+1), 0, first)
	}
	return Plan{Prompt: prompt, TaskType: task, Options: options}
}

// Run runs the plan with the chosen option, writes the answer to out and
// records the task, whatever its outcome. It returns what the task used.
func (e *Engine) Run(ctx context.Context, plan Plan, choice router.Option, out io.Writer) (core.Usage, error) {
	projectID, err := e.memory.ProjectID(ctx, e.dir)
	if err != nil {
		return core.Usage{}, err
	}

	start := time.Now()
	usage, runErr := choice.Runner.Run(ctx, plan.Prompt, choice.Model.ID, out)

	event := core.Event{
		ProjectID: projectID,
		CreatedAt: start,
		Prompt:    plan.Prompt,
		TaskType:  string(plan.TaskType),
		Provider:  choice.Provider.ID(),
		Model:     choice.Model.ID,
		Outcome:   outcomeOf(ctx, runErr),
		Duration:  time.Since(start),
		Usage:     usage,
	}
	// A cancelled task is still recorded, so saving must not use the cancelled context.
	if _, err := e.memory.AddEvent(context.WithoutCancel(ctx), event); err != nil {
		return usage, errors.Join(runErr, fmt.Errorf("record task: %w", err))
	}
	return usage, runErr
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
