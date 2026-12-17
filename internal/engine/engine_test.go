package engine

import (
	"context"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	"zeusai/internal/catalog"
	"zeusai/internal/core"
	"zeusai/internal/router"
)

type fakeMemory struct {
	events   []core.Event
	memories []core.Memory
}

func (f *fakeMemory) ProjectID(context.Context, string) (int64, error) { return 7, nil }
func (f *fakeMemory) AddEvent(_ context.Context, e core.Event) (int64, error) {
	f.events = append(f.events, e)
	return int64(len(f.events)), nil
}
func (f *fakeMemory) AddMemory(_ context.Context, m core.Memory) error {
	m.ID = int64(len(f.memories) + 1)
	f.memories = append(f.memories, m)
	return nil
}
func (f *fakeMemory) Search(_ context.Context, _ int64, query string, limit int) ([]core.Memory, error) {
	var found []core.Memory
	for _, m := range f.memories {
		for _, w := range strings.Fields(query) {
			if strings.Contains(m.Content, w) {
				found = append(found, m)
				break
			}
		}
	}
	return found[:min(len(found), limit)], nil
}
func (f *fakeMemory) Memories(_ context.Context, _ int64, kind core.MemoryKind, limit int) ([]core.Memory, error) {
	var found []core.Memory
	for _, m := range f.memories {
		if kind == "" || m.Kind == kind {
			found = append(found, m)
		}
	}
	return found[:min(len(found), limit)], nil
}
func (f *fakeMemory) Forget(context.Context, int64) error {
	f.memories = nil
	return nil
}

type fakeStates struct {
	saved   []core.ProviderState
	since   []time.Time
	windows []core.PlanWindow
}

func (f *fakeStates) Record(context.Context, core.UsageRecord) error { return nil }
func (f *fakeStates) State(_ context.Context, id string) (core.ProviderState, error) {
	return core.ProviderState{Provider: id, Access: core.AccessSubscription}, nil
}
func (f *fakeStates) SetState(_ context.Context, st core.ProviderState) error {
	f.saved = append(f.saved, st)
	return nil
}
func (f *fakeStates) Totals(_ context.Context, since time.Time) ([]core.UsageTotal, error) {
	f.since = append(f.since, since)
	return []core.UsageTotal{{Provider: "a", Tasks: 1}}, nil
}
func (f *fakeStates) SetWindows(_ context.Context, _ string, w []core.PlanWindow) error {
	f.windows = w
	return nil
}
func (f *fakeStates) Windows(context.Context) ([]core.PlanWindow, error) { return f.windows, nil }

type fakeAI struct {
	id      string
	answer  string
	err     error
	windows []core.PlanWindow
	ran     *[]string
	prompts *[]string
}

func (f fakeAI) ID() string                 { return f.id }
func (f fakeAI) Name() string               { return "AI " + f.id }
func (f fakeAI) Website() string            { return "" }
func (f fakeAI) DefaultAccess() core.Access { return core.AccessUnknown }
func (f fakeAI) Detect(context.Context) (string, error) {
	return "", nil
}
func (f fakeAI) Run(_ context.Context, prompt, model string, out io.Writer) (core.Usage, error) {
	*f.ran = append(*f.ran, f.id+"/"+model)
	if f.prompts != nil {
		*f.prompts = append(*f.prompts, prompt)
	}
	io.WriteString(out, f.answer)
	return core.Usage{InputTokens: 100, OutputTokens: 20, Windows: f.windows}, f.err
}

func candidate(ai fakeAI, model string, quality int) router.Candidate {
	return router.Candidate{Provider: ai, Runner: ai, Model: catalog.Model{
		ID: model, Name: model, Speed: 3, Cost: 3, Quality: map[core.TaskType]int{"default": quality},
	}}
}

func newEngine(memory *fakeMemory, states *fakeStates, candidates ...router.Candidate) *Engine {
	return New(memory, states, "C:/project", candidates, nil)
}

func run(e *Engine, prompt string) (string, error) {
	plan := e.Plan(prompt)
	var out strings.Builder
	_, err := e.Run(context.Background(), plan, plan.Options[0], &out)
	return out.String(), err
}

func TestPlanRanksForTheTaskType(t *testing.T) {
	var ran []string
	ai := fakeAI{id: "a", ran: &ran}
	plan := newEngine(&fakeMemory{}, &fakeStates{}, candidate(ai, "weak", 2), candidate(ai, "strong", 5)).Plan("fix the bug in the login")

	if plan.TaskType != core.TaskDebug || plan.Options[0].Model.ID != "strong" {
		t.Errorf("plan = %s with %s first; want debug with strong first", plan.TaskType, plan.Options[0].Model.ID)
	}
}

func TestPlanPutsTheChosenAIFirst(t *testing.T) {
	var ran []string
	ai := fakeAI{id: "a", ran: &ran}
	e := New(&fakeMemory{}, &fakeStates{}, "C:/project",
		[]router.Candidate{candidate(ai, "weak", 2), candidate(ai, "mid", 3), candidate(ai, "strong", 5)},
		map[core.TaskType]core.Assignment{core.TaskDebug: {Provider: "a", Model: "weak"}})

	var got []string
	for _, o := range e.Plan("fix the bug in the login").Options {
		got = append(got, o.Model.ID)
	}
	if strings.Join(got, " ") != "weak strong mid" {
		t.Errorf("options = %v, want the chosen one first and the rest by rank", got)
	}
}

func TestRunRecordsEveryOutcome(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	tests := []struct {
		name string
		ctx  context.Context
		err  error
		want core.Outcome
	}{
		{"ok", context.Background(), nil, core.OutcomeOK},
		{"failed", context.Background(), errors.New("tool failed"), core.OutcomeFailed},
		{"cancelled", cancelled, context.Canceled, core.OutcomeCancelled},
		{"limit", context.Background(), core.LimitError{}, core.OutcomeLimit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ran []string
			memory := &fakeMemory{}
			e := newEngine(memory, &fakeStates{}, candidate(fakeAI{id: "a", err: tt.err, ran: &ran}, "sonnet", 4))
			plan := e.Plan("fix the bug")

			usage, err := e.Run(tt.ctx, plan, plan.Options[0], io.Discard)

			if !errors.Is(err, tt.err) || len(memory.events) != 1 {
				t.Fatalf("err = %v with %d events, want %v with 1", err, len(memory.events), tt.err)
			}
			e0 := memory.events[0]
			if e0.Outcome != tt.want || e0.ProjectID != 7 || e0.Provider != "a" || e0.Model != "sonnet" || e0.TaskType != "debug" || !reflect.DeepEqual(e0.Usage, usage) {
				t.Errorf("event = %+v", e0)
			}
		})
	}
}

func TestRunFallsBackWhenTheAIFailsBeforeAnswering(t *testing.T) {
	var ran []string
	memory := &fakeMemory{}
	e := newEngine(memory, &fakeStates{},
		candidate(fakeAI{id: "a", err: errors.New("model not available"), ran: &ran}, "best", 5),
		candidate(fakeAI{id: "b", answer: "fixed", ran: &ran}, "next", 4))

	out, err := run(e, "fix the bug")

	if err != nil || strings.Join(ran, " ") != "a/best b/next" {
		t.Fatalf("ran %v, err %v; want the next AI to answer", ran, err)
	}
	if !strings.Contains(out, "AI a could not answer: model not available") || !strings.Contains(out, "Trying AI b, model next.") || !strings.HasSuffix(out, "fixed") {
		t.Errorf("out = %q, want the switch explained before the answer", out)
	}
	if len(memory.events) != 2 || memory.events[0].Outcome != core.OutcomeFailed || memory.events[1].Outcome != core.OutcomeOK {
		t.Errorf("events = %+v, want both attempts recorded", memory.events)
	}
}

func TestRunKeepsAPartAnswer(t *testing.T) {
	var ran []string
	e := newEngine(&fakeMemory{}, &fakeStates{},
		candidate(fakeAI{id: "a", answer: "I edited main.go and", err: errors.New("connection lost"), ran: &ran}, "best", 5),
		candidate(fakeAI{id: "b", ran: &ran}, "next", 4))

	_, err := run(e, "fix the bug")

	if err == nil || len(ran) != 1 {
		t.Errorf("ran %v; an AI that already answered, and maybe edited files, must not be followed by another", ran)
	}
}

func TestRunTriesAtMostThreeAIs(t *testing.T) {
	var ran []string
	var candidates []router.Candidate
	for _, id := range []string{"a", "b", "c", "d"} {
		candidates = append(candidates, candidate(fakeAI{id: id, err: errors.New("down"), ran: &ran}, "m", 3))
	}

	_, err := run(newEngine(&fakeMemory{}, &fakeStates{}, candidates...), "fix the bug")

	if err == nil || len(ran) != 3 {
		t.Errorf("ran %v, want 3 attempts and the last error", ran)
	}
}

func TestLimitedAIIsSkippedUntilReset(t *testing.T) {
	var ran []string
	resetAt := time.Now().Add(2 * time.Hour).Truncate(time.Second)
	states := &fakeStates{}
	e := newEngine(&fakeMemory{}, states,
		candidate(fakeAI{id: "a", err: core.LimitError{ResetAt: resetAt}, ran: &ran}, "best", 5),
		candidate(fakeAI{id: "b", answer: "ok", ran: &ran}, "next", 4))

	run(e, "fix the bug")
	run(e, "fix the bug again")

	if strings.Join(ran, " ") != "a/best b/next b/next" {
		t.Errorf("ran %v, want the limited AI skipped on the next task", ran)
	}
	if len(states.saved) != 1 || states.saved[0].Status != core.StatusLimitReached || !states.saved[0].ResetAt.Equal(resetAt) || states.saved[0].Access != core.AccessSubscription {
		t.Errorf("saved %+v, want the limit and its reset time kept with the rest of the state", states.saved)
	}
}

func TestUsageReport(t *testing.T) {
	var ran []string
	window := core.PlanWindow{Provider: "a", Name: "5-hour", Used: 0.5}
	states := &fakeStates{}
	e := newEngine(&fakeMemory{}, states, candidate(fakeAI{id: "a", answer: "ok", windows: []core.PlanWindow{window}, ran: &ran}, "m", 3))
	run(e, "fix the bug")

	r, err := e.Usage(context.Background())

	if err != nil || len(r.Today) != 1 || len(r.Week) != 1 || len(r.Windows) != 1 || r.Windows[0] != window {
		t.Fatalf("report = %+v, err %v; want totals and the plan window the task reported", r, err)
	}
	today, week := states.since[0], states.since[1]
	if today.Hour() != 0 || today.Minute() != 0 || time.Since(week) < 7*24*time.Hour-time.Minute {
		t.Errorf("since today %v and week %v; want midnight and seven days ago", today, week)
	}
}

func TestMemoryCarriesWorkToTheNextAI(t *testing.T) {
	var ran, prompts []string
	memory := &fakeMemory{}
	e := newEngine(memory, &fakeStates{},
		candidate(fakeAI{id: "a", answer: "Added login in auth.go", ran: &ran, prompts: &prompts}, "m", 3))
	if err := e.Remember(context.Background(), "Use tabs."); err != nil {
		t.Fatal(err)
	}

	run(e, "add login")
	run(e, "fix login bug")

	if prompts[0] != "Context from Zeus about earlier work in this project, possibly done by other AIs:\n\n[Note from the user]\nUse tabs.\n\nThe task:\nadd login" {
		t.Errorf("first prompt = %q, want only the note before the task", prompts[0])
	}
	if !strings.Contains(prompts[1], "[Earlier task]\nTask: add login\nDone by: AI a, model m\nResult: Added login in auth.go") || !strings.HasSuffix(prompts[1], "fix login bug") {
		t.Errorf("second prompt = %q, want the earlier task before the new one", prompts[1])
	}
	if memory.events[1].Prompt != "fix login bug" {
		t.Errorf("recorded prompt = %q, want what the user typed", memory.events[1].Prompt)
	}
	if len(memory.memories) != 3 || memory.memories[1].EventID != 1 {
		t.Errorf("memories = %+v, want the note and one summary per task, linked to its event", memory.memories)
	}
}

func TestFailedTasksAreNotRemembered(t *testing.T) {
	var ran []string
	memory := &fakeMemory{}
	e := newEngine(memory, &fakeStates{}, candidate(fakeAI{id: "a", err: errors.New("down"), ran: &ran}, "m", 3))

	run(e, "add login")

	if len(memory.memories) != 0 {
		t.Errorf("memories = %+v, want none for a failed task", memory.memories)
	}
}

func TestMemoriesAndForget(t *testing.T) {
	memory := &fakeMemory{}
	e := newEngine(memory, &fakeStates{})
	ctx := context.Background()
	e.Remember(ctx, "Use tabs.")

	list, err := e.Memories(ctx)
	if err != nil || len(list) != 1 || list[0].Content != "Use tabs." || list[0].ProjectID != 7 {
		t.Fatalf("memories = %+v, err %v", list, err)
	}
	if err := e.Forget(ctx); err != nil || len(memory.memories) != 0 {
		t.Errorf("forget left %d, err %v", len(memory.memories), err)
	}
}
