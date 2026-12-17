package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"zeusai/internal/classifier"
	"zeusai/internal/core"
	"zeusai/internal/memory"
	"zeusai/internal/ports"
	"zeusai/internal/router"
)

const (
	maxAttempts      = 3
	unknownLimitWait = time.Hour
	maxNotes         = 10
	maxRelated       = 3
	maxListed        = 20
)

type Engine struct {
	memory     ports.MemoryStore
	states     ports.UsageStore
	dir        string
	candidates []router.Candidate
	tasks      map[core.TaskType]core.Assignment

	mu      sync.Mutex
	limited map[string]time.Time
}

func New(memory ports.MemoryStore, states ports.UsageStore, dir string, candidates []router.Candidate, tasks map[core.TaskType]core.Assignment) *Engine {
	return &Engine{memory: memory, states: states, dir: dir, candidates: candidates, tasks: tasks, limited: map[string]time.Time{}}
}

type Plan struct {
	Prompt   string
	TaskType core.TaskType
	Options  []router.Option
}

func (e *Engine) Plan(prompt string) Plan {
	task := classifier.Classify(prompt)
	available := slices.DeleteFunc(slices.Clone(e.candidates), func(c router.Candidate) bool { return e.isLimited(c.Provider.ID()) })
	options := router.Rank(task, available)
	chosen := slices.IndexFunc(options, func(o router.Option) bool { return o.Matches(e.tasks[task]) })
	if chosen > 0 {
		first := options[chosen]
		options = slices.Insert(slices.Delete(options, chosen, chosen+1), 0, first)
	}
	return Plan{Prompt: prompt, TaskType: task, Options: options}
}

func (e *Engine) Run(ctx context.Context, plan Plan, choice router.Option, out io.Writer) (core.Usage, error) {
	projectID, err := e.memory.ProjectID(ctx, e.dir)
	if err != nil {
		return core.Usage{}, err
	}
	prompt, err := e.recall(ctx, projectID, plan.Prompt)
	if err != nil {
		return core.Usage{}, err
	}
	rest := slices.DeleteFunc(slices.Clone(plan.Options), func(o router.Option) bool {
		return o.Provider.ID() == choice.Provider.ID() && o.Model.ID == choice.Model.ID
	})

	var usage core.Usage
	var failed *router.Option
	tried := 0
	for _, o := range append([]router.Option{choice}, rest...) {
		if tried == maxAttempts {
			break
		}
		if e.isLimited(o.Provider.ID()) {
			continue
		}
		if failed != nil {
			fmt.Fprintf(out, "\n%s could not answer: %v\nTrying %s, model %s.\n\n", failed.Provider.Name(), err, o.Provider.Name(), o.Model.Name)
		}
		tried++
		answer := &recorder{w: out}
		usage, err = e.attempt(ctx, projectID, plan, prompt, o, answer)
		if err == nil || ctx.Err() != nil || answer.text.Len() > 0 {
			return usage, err
		}
		failed = &o
	}
	if tried == 0 {
		return usage, core.ErrNoProviderAvailable
	}
	return usage, err
}

func (e *Engine) attempt(ctx context.Context, projectID int64, plan Plan, prompt string, o router.Option, answer *recorder) (core.Usage, error) {
	start := time.Now()
	usage, runErr := o.Runner.Run(ctx, prompt, o.Model.ID, answer)
	if errors.Is(runErr, core.ErrLimitReached) {
		e.limit(ctx, o.Provider.ID(), runErr)
	}
	if len(usage.Windows) > 0 {
		e.states.SetWindows(context.WithoutCancel(ctx), o.Provider.ID(), usage.Windows)
	}

	event := core.Event{
		ProjectID: projectID,
		CreatedAt: start,
		Prompt:    plan.Prompt,
		TaskType:  string(plan.TaskType),
		Provider:  o.Provider.ID(),
		Model:     o.Model.ID,
		Outcome:   outcomeOf(ctx, runErr),
		Duration:  time.Since(start),
		Usage:     usage,
	}
	ctx = context.WithoutCancel(ctx)
	eventID, err := e.memory.AddEvent(ctx, event)
	if err != nil {
		return usage, errors.Join(runErr, fmt.Errorf("record task: %w", err))
	}
	if runErr != nil {
		return usage, runErr
	}
	summary := memory.Summary(plan.Prompt, o.Provider.Name()+", model "+o.Model.Name, answer.text.String())
	if err := e.memory.AddMemory(ctx, core.Memory{ProjectID: projectID, CreatedAt: time.Now(), Kind: core.MemorySummary, Content: summary, EventID: eventID}); err != nil {
		return usage, fmt.Errorf("remember task: %w", err)
	}
	return usage, nil
}

func (e *Engine) recall(ctx context.Context, projectID int64, prompt string) (string, error) {
	notes, err := e.memory.Memories(ctx, projectID, core.MemoryNote, maxNotes)
	if err != nil {
		return "", err
	}
	related, err := e.memory.Search(ctx, projectID, prompt, maxRelated+maxNotes)
	if err != nil {
		return "", err
	}
	related = slices.DeleteFunc(related, func(m core.Memory) bool { return m.Kind == core.MemoryNote })
	return memory.Context(append(notes, related[:min(len(related), maxRelated)]...), prompt), nil
}

func (e *Engine) Remember(ctx context.Context, note string) error {
	projectID, err := e.memory.ProjectID(ctx, e.dir)
	if err != nil {
		return err
	}
	return e.memory.AddMemory(ctx, core.Memory{ProjectID: projectID, CreatedAt: time.Now(), Kind: core.MemoryNote, Content: note})
}

func (e *Engine) Memories(ctx context.Context) ([]core.Memory, error) {
	projectID, err := e.memory.ProjectID(ctx, e.dir)
	if err != nil {
		return nil, err
	}
	return e.memory.Memories(ctx, projectID, "", maxListed)
}

func (e *Engine) Forget(ctx context.Context) error {
	projectID, err := e.memory.ProjectID(ctx, e.dir)
	if err != nil {
		return err
	}
	return e.memory.Forget(ctx, projectID)
}

func (e *Engine) limit(ctx context.Context, provider string, err error) {
	until := time.Now().Add(unknownLimitWait)
	var limit core.LimitError
	if errors.As(err, &limit) && !limit.ResetAt.IsZero() {
		until = limit.ResetAt
	}
	e.mu.Lock()
	e.limited[provider] = until
	e.mu.Unlock()

	ctx = context.WithoutCancel(ctx)
	st, err := e.states.State(ctx, provider)
	if err != nil {
		st = core.ProviderState{Provider: provider, Access: core.AccessUnknown}
	}
	st.Status, st.ResetAt, st.CheckedAt = core.StatusLimitReached, until, time.Now()
	e.states.SetState(ctx, st)
}

type Report struct {
	Today   []core.UsageTotal
	Week    []core.UsageTotal
	Windows []core.PlanWindow
}

func (e *Engine) Usage(ctx context.Context) (Report, error) {
	now := time.Now()
	y, m, d := now.Date()
	var r Report
	var err error
	if r.Today, err = e.states.Totals(ctx, time.Date(y, m, d, 0, 0, 0, 0, now.Location())); err != nil {
		return r, err
	}
	if r.Week, err = e.states.Totals(ctx, now.AddDate(0, 0, -7)); err != nil {
		return r, err
	}
	r.Windows, err = e.states.Windows(ctx)
	return r, err
}

func (e *Engine) isLimited(provider string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return time.Now().Before(e.limited[provider])
}

type recorder struct {
	w    io.Writer
	text strings.Builder
}

func (r *recorder) Write(p []byte) (int, error) {
	r.text.Write(p)
	return r.w.Write(p)
}

func outcomeOf(ctx context.Context, err error) core.Outcome {
	switch {
	case err == nil:
		return core.OutcomeOK
	case ctx.Err() != nil:
		return core.OutcomeCancelled
	case errors.Is(err, core.ErrLimitReached):
		return core.OutcomeLimit
	default:
		return core.OutcomeFailed
	}
}
