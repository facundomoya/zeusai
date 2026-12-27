package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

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

var (
	errNoAnswer  = errors.New("it finished without saying anything")
	errNoChanges = errors.New("it did not change any files, read its answer above in case the change was already there")
	errNoChecks  = errors.New("it did not say if the checks pass")
)

type Engine struct {
	memory     ports.MemoryStore
	states     ports.UsageStore
	git        ports.VersionControl
	dir        string
	candidates []router.Candidate
	tasks      map[core.TaskType]core.Assignment

	last *changes

	mu      sync.Mutex
	limited map[string]time.Time
	builder core.Assignment
}

func New(memory ports.MemoryStore, states ports.UsageStore, git ports.VersionControl, dir string, candidates []router.Candidate, tasks map[core.TaskType]core.Assignment) *Engine {
	return &Engine{memory: memory, states: states, git: git, dir: dir, candidates: candidates, tasks: tasks, limited: map[string]time.Time{}}
}

func (e *Engine) Move(dir string) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if err := os.Chdir(dir); err != nil {
		return "", fmt.Errorf("could not open the folder %s", dir)
	}
	e.dir, e.last = dir, nil
	return dir, nil
}

func (e *Engine) options(task core.TaskType) []router.Option {
	available := slices.DeleteFunc(slices.Clone(e.candidates), func(c router.Candidate) bool { return e.isLimited(c.Provider.ID()) })
	options := router.Rank(task, available)
	chosen := slices.IndexFunc(options, func(o router.Option) bool { return o.Matches(e.tasks[task]) })
	if chosen > 0 {
		first := options[chosen]
		options = slices.Insert(slices.Delete(options, chosen, chosen+1), 0, first)
	}
	if task == core.TaskVerify {
		if i := slices.IndexFunc(options, e.built); i >= 0 {
			builder := options[i]
			options = append(slices.Delete(options, i, i+1), builder)
		}
	}
	return options
}

func (e *Engine) built(o router.Option) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return o.Matches(e.builder)
}

func (e *Engine) Choice(task core.TaskType) (router.Option, bool) {
	options := e.options(task)
	if len(options) == 0 {
		return router.Option{}, false
	}
	return options[0], true
}

func (e *Engine) Run(ctx context.Context, job *Job, task core.TaskType, out io.Writer) (core.Usage, error) {
	projectID, err := e.memory.ProjectID(ctx, e.dir)
	if err != nil {
		return core.Usage{}, err
	}
	prompt := job.prompt(task)
	if task == core.TaskUnderstand {
		if prompt, err = e.recall(ctx, projectID, job.Request, prompt); err != nil {
			return core.Usage{}, err
		}
	}

	var files []string
	if task == core.TaskUnderstand {
		files = job.Files
	}
	changing := task == core.TaskBuild || task == core.TaskVerify
	if changing {
		e.track(ctx, job, out)
		defer e.tracked(ctx, job)
	}
	var usage core.Usage
	var failed *router.Option
	tried, unreadable := 0, false
	for _, o := range e.options(task) {
		if tried == maxAttempts {
			break
		}
		if e.isLimited(o.Provider.ID()) {
			continue
		}
		if !reads(o.Runner, files) {
			unreadable = true
			continue
		}
		if failed != nil {
			fmt.Fprintf(out, "\n%s could not do this step: %v\nTrying %s, model %s.\n\n", failed.Provider.Name(), err, o.Provider.Name(), o.Model.Name)
		}
		if task == core.TaskVerify && e.built(o) {
			fmt.Fprint(out, "The AI that built this is also checking it, because no other one is available. Turn on another AI or model in config for a second opinion.\n\n")
		}
		tried++
		answer := &recorder{w: out}
		var eventID int64
		usage, eventID, err = e.attempt(ctx, projectID, job, task, prompt, core.RunOptions{Edits: changing, Commands: task == core.TaskVerify, Files: files}, o, answer)
		if err == nil {
			message := ""
			if changing {
				message = job.commitMessage(task)
			}
			if task == core.TaskBuild {
				e.mu.Lock()
				e.builder = core.Assignment{Provider: o.Provider.ID(), Model: o.Model.ID}
				e.mu.Unlock()
			}
			job.finish(task, answer.text.String())
			if job.Waiting == WaitApproval && task == core.TaskUnderstand {
				e.saveSpec(job, out)
			}
			if changing {
				e.commit(ctx, projectID, job, message, out)
			}
			if job.Next(task) == "" && job.Waiting == WaitNone {
				return usage, e.remember(ctx, projectID, eventID, job.Request, o, answer.text.String())
			}
			return usage, nil
		}
		idle := errors.Is(err, errNoChanges) || errors.Is(err, errNoChecks)
		if ctx.Err() != nil || (answer.said() && !idle) {
			return usage, err
		}
		failed = &o
	}
	if tried == 0 && unreadable {
		return usage, errors.New("none of your AIs can read these files, turn on one that reads images and PDF in config")
	}
	if tried == 0 {
		return usage, core.ErrNoProviderAvailable
	}
	return usage, fmt.Errorf("%s could not do this step, and there is no other AI to try: %w", failed.Provider.Name(), err)
}

func (e *Engine) attempt(ctx context.Context, projectID int64, job *Job, task core.TaskType, prompt string, opts core.RunOptions, o router.Option, answer *recorder) (core.Usage, int64, error) {
	start := time.Now()
	usage, runErr := o.Runner.Run(ctx, prompt, o.Model.ID, opts, answer)
	if runErr == nil && !answer.said() {
		runErr = errNoAnswer
	}
	if runErr == nil {
		runErr = e.worked(ctx, job, task, answer.text.String())
	}
	if errors.Is(runErr, core.ErrLimitReached) {
		e.limit(ctx, o.Provider.ID(), runErr)
	}
	if len(usage.Windows) > 0 {
		e.states.SetWindows(context.WithoutCancel(ctx), o.Provider.ID(), usage.Windows)
	}

	event := core.Event{
		ProjectID:   projectID,
		CreatedAt:   start,
		Prompt:      job.Request,
		TaskType:    string(task),
		Provider:    o.Provider.ID(),
		Model:       o.Model.ID,
		Outcome:     outcomeOf(ctx, runErr),
		Duration:    time.Since(start),
		Usage:       usage,
		Attachments: opts.Files,
	}
	eventID, err := e.memory.AddEvent(context.WithoutCancel(ctx), event)
	if err != nil {
		return usage, 0, errors.Join(runErr, fmt.Errorf("record task: %w", err))
	}
	return usage, eventID, runErr
}

func (e *Engine) worked(ctx context.Context, job *Job, task core.TaskType, answer string) error {
	switch task {
	case core.TaskBuild:
		if e.untouched(ctx, job) {
			return errNoChanges
		}
	case core.TaskVerify:
		if passed, failed := countChecks(answer); len(job.Checks) > 0 && passed+failed == 0 {
			return errNoChecks
		}
	}
	return nil
}

func (e *Engine) remember(ctx context.Context, projectID, eventID int64, request string, o router.Option, answer string) error {
	summary := memory.Summary(request, o.Provider.Name()+", model "+o.Model.Name, answer)
	m := core.Memory{ProjectID: projectID, CreatedAt: time.Now(), Kind: core.MemorySummary, Content: summary, EventID: eventID}
	if err := e.memory.AddMemory(context.WithoutCancel(ctx), m); err != nil {
		return fmt.Errorf("remember task: %w", err)
	}
	return nil
}

func (e *Engine) recall(ctx context.Context, projectID int64, query, prompt string) (string, error) {
	notes, err := e.memory.Memories(ctx, projectID, core.MemoryNote, maxNotes)
	if err != nil {
		return "", err
	}
	related, err := e.memory.Search(ctx, projectID, query, maxRelated+maxNotes)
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

func (r *recorder) Activity(text string) {
	if w, ok := r.w.(ports.ActivityWriter); ok {
		w.Activity(text)
	}
}

func (r *recorder) said() bool { return strings.TrimSpace(r.text.String()) != "" }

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
