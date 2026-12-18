package engine

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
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
	dirs     []string
}

func (f *fakeMemory) ProjectID(_ context.Context, dir string) (int64, error) {
	f.dirs = append(f.dirs, dir)
	return 7, nil
}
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
func (f fakeAI) Run(_ context.Context, prompt, model string, opts core.RunOptions, out io.Writer) (core.Usage, error) {
	*f.ran = append(*f.ran, f.id+"/"+model)
	if opts.Commands {
		*f.ran = append(*f.ran, "commands")
	}
	for _, file := range opts.Files {
		*f.ran = append(*f.ran, "file "+filepath.Base(file))
	}
	if f.prompts != nil {
		*f.prompts = append(*f.prompts, prompt)
	}
	io.WriteString(out, f.answer)
	return core.Usage{InputTokens: 100, OutputTokens: 20, Windows: f.windows}, f.err
}

type seeingAI struct{ fakeAI }

func (seeingAI) Reads(core.FileKind) bool { return true }

func candidate(ai fakeAI, model string, quality int) router.Candidate {
	return router.Candidate{Provider: ai, Runner: ai, Model: catalog.Model{
		ID: model, Name: model, Speed: 3, Cost: 3, Quality: map[core.TaskType]int{"default": quality},
	}}
}

func newEngine(memory *fakeMemory, states *fakeStates, candidates ...router.Candidate) *Engine {
	return New(memory, states, "C:/project", candidates, nil)
}

func run(e *Engine, request string) (string, error) {
	var out strings.Builder
	_, err := e.Run(context.Background(), NewJob(request), core.TaskArchitecture, &out)
	return out.String(), err
}

func TestChoiceUsesConfigThenRank(t *testing.T) {
	var ran []string
	ai := fakeAI{id: "a", ran: &ran}
	e := New(&fakeMemory{}, &fakeStates{}, "C:/project",
		[]router.Candidate{candidate(ai, "weak", 2), candidate(ai, "mid", 3), candidate(ai, "strong", 5)},
		map[core.TaskType]core.Assignment{core.TaskImplement: {Provider: "a", Model: "weak"}})

	if c, _ := e.Choice(core.TaskImplement); c.Model.ID != "weak" {
		t.Errorf("implement uses %s, want the one chosen in config", c.Model.ID)
	}
	if c, _ := e.Choice(core.TaskTests); c.Model.ID != "strong" {
		t.Errorf("tests uses %s, want the best ranked", c.Model.ID)
	}
	if _, ok := newEngine(&fakeMemory{}, &fakeStates{}).Choice(core.TaskTests); ok {
		t.Error("with no AI on there is no choice")
	}
}

func TestJobGoesStepByStep(t *testing.T) {
	var ran, prompts []string
	ais := map[core.TaskType]fakeAI{
		core.TaskArchitecture: {id: "planner", answer: "1. Add index.html\nTASK: Create the page\nTASK: Add the styles\nZEUS PLAN", ran: &ran, prompts: &prompts},
		core.TaskImplement:    {id: "coder", answer: "Created index.html", ran: &ran, prompts: &prompts},
		core.TaskTests:        {id: "tester", answer: "Checked the page, all good", ran: &ran, prompts: &prompts},
		core.TaskExplain:      {id: "explainer", answer: "Hice una página.", ran: &ran, prompts: &prompts},
	}
	var candidates []router.Candidate
	tasks := map[core.TaskType]core.Assignment{}
	for task, ai := range ais {
		candidates = append(candidates, candidate(ai, "m", 3))
		tasks[task] = core.Assignment{Provider: ai.id, Model: "m"}
	}
	memory := &fakeMemory{}
	e := New(memory, &fakeStates{}, "C:/project", candidates, tasks)
	job := NewJob("make a page")
	ctx := context.Background()

	if _, err := e.Run(ctx, job, core.TaskArchitecture, io.Discard); err != nil {
		t.Fatal(err)
	}
	if job.Answered || !strings.HasPrefix(job.Plan, "1. Add index.html") || strings.Join(job.Tasks, "|") != "Create the page|Add the styles" {
		t.Fatalf("job = %+v, want a plan with its tasks waiting for approval", job)
	}
	for _, task := range BuildSteps {
		for {
			if _, err := e.Run(ctx, job, task, io.Discard); err != nil {
				t.Fatal(err)
			}
			if task != core.TaskImplement || !job.TasksLeft() {
				break
			}
		}
	}

	if strings.Join(ran, " ") != "planner/m coder/m coder/m tester/m commands explainer/m" {
		t.Errorf("ran %v, want each step done by its own AI, and commands allowed only for tests", ran)
	}
	for i, want := range []string{"Do only this task now: Create the page", "Do only this task now: Add the styles\nThese tasks are already done: Create the page", "What the implementation step reported:\nCreated index.html\nCreated index.html", "What the testing step reported:\nChecked the page, all good"} {
		if !strings.Contains(prompts[i+1], want) {
			t.Errorf("call %d prompt is missing %q:\n%s", i+2, want, prompts[i+1])
		}
	}
	if !strings.Contains(prompts[1], "The approved plan:\n1. Add index.html") {
		t.Errorf("the implement step must get the plan:\n%s", prompts[1])
	}
	if !strings.Contains(prompts[0], "do not change any files") || strings.Contains(prompts[0], "The approved plan") {
		t.Errorf("the planning prompt must ask for a plan only:\n%s", prompts[0])
	}
	if len(memory.events) != 5 || memory.events[1].TaskType != "implement" || memory.events[1].Prompt != "make a page" {
		t.Errorf("events = %+v, want one per step with the user's request", memory.events)
	}
	if len(memory.memories) != 1 || !strings.Contains(memory.memories[0].Content, "Result: Hice una página.") || memory.memories[0].EventID != 5 {
		t.Errorf("memories = %+v, want only the final explanation remembered", memory.memories)
	}
}

func TestFeedbackRevisesThePlan(t *testing.T) {
	var ran, prompts []string
	e := newEngine(&fakeMemory{}, &fakeStates{}, candidate(fakeAI{id: "a", answer: "Plan B\nZEUS PLAN", ran: &ran, prompts: &prompts}, "m", 3))
	job := NewJob("make a page")
	job.Plan, job.Feedback = "Plan A", "use blue"

	e.Run(context.Background(), job, core.TaskArchitecture, io.Discard)

	if !strings.Contains(prompts[0], "Your previous plan:\nPlan A\n\nThe user asked for these changes to it:\nuse blue") {
		t.Errorf("prompt = %q, want the old plan and the changes", prompts[0])
	}
	if job.Plan != "Plan B" || job.Feedback != "" {
		t.Errorf("job = %+v, want the new plan and no pending changes", job)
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
			e := newEngine(memory, &fakeStates{}, candidate(fakeAI{id: "a", answer: "done", err: tt.err, ran: &ran}, "sonnet", 4))

			usage, err := e.Run(tt.ctx, NewJob("fix the bug"), core.TaskArchitecture, io.Discard)

			if !errors.Is(err, tt.err) || len(memory.events) != 1 {
				t.Fatalf("err = %v with %d events, want %v with 1", err, len(memory.events), tt.err)
			}
			e0 := memory.events[0]
			if e0.Outcome != tt.want || e0.ProjectID != 7 || e0.Provider != "a" || e0.Model != "sonnet" || e0.TaskType != "architecture" || !reflect.DeepEqual(e0.Usage, usage) {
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
		candidate(fakeAI{id: "a", answer: "The login lives in auth.go", ran: &ran, prompts: &prompts}, "m", 3))
	if err := e.Remember(context.Background(), "Use tabs."); err != nil {
		t.Fatal(err)
	}

	run(e, "where is the login")
	run(e, "how does the login work")

	if !strings.HasPrefix(prompts[0], "Context from Zeus about earlier work in this project, possibly done by other AIs:\n\n[Note from the user]\nUse tabs.\n\nThe task:\n") || !strings.HasSuffix(prompts[0], "The request:\nwhere is the login") {
		t.Errorf("first prompt = %q, want the note before the planning step", prompts[0])
	}
	if !strings.Contains(prompts[1], "[Earlier task]\nTask: where is the login\nDone by: AI a, model m\nResult: The login lives in auth.go") {
		t.Errorf("second prompt = %q, want the earlier answer before the new request", prompts[1])
	}
	if len(memory.memories) != 3 || memory.memories[1].EventID != 1 {
		t.Errorf("memories = %+v, want the note and each answered question, linked to its event", memory.memories)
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

func TestSilentAIIsFollowedByTheNext(t *testing.T) {
	var ran []string
	e := newEngine(&fakeMemory{}, &fakeStates{},
		candidate(fakeAI{id: "a", answer: "  \n", ran: &ran}, "best", 5),
		candidate(fakeAI{id: "b", answer: "done", ran: &ran}, "next", 4))

	out, err := run(e, "make a page")

	if err != nil || len(ran) != 2 || !strings.Contains(out, "AI a could not answer: it finished without saying anything") {
		t.Errorf("ran %v, out %q, err %v; want the next AI to take over", ran, out, err)
	}
}

func TestPlanWithoutTasksIsOneTask(t *testing.T) {
	job := NewJob("make a page")
	job.finish(core.TaskArchitecture, "Edit index.html\nZEUS PLAN")
	if strings.Join(job.Tasks, "|") != "make a page" || !job.TasksLeft() {
		t.Errorf("tasks = %v, want the whole request as one task", job.Tasks)
	}
}

func TestMoveChangesTheProject(t *testing.T) {
	t.Chdir(t.TempDir())
	target := t.TempDir()
	memory := &fakeMemory{}
	e := newEngine(memory, &fakeStates{})

	dir, err := e.Move(target)
	if err != nil || dir != target || e.dir != target {
		t.Fatalf("move gave %q, %v; want %q", dir, err, target)
	}
	if now, _ := os.Getwd(); now != target {
		t.Errorf("the AIs would work in %q, want %q", now, target)
	}
	e.Remember(context.Background(), "Use tabs.")
	if memory.dirs[len(memory.dirs)-1] != target {
		t.Errorf("memory used %v, want the new folder", memory.dirs)
	}

	if _, err := e.Move(filepath.Join(target, "missing")); err == nil || e.dir != target {
		t.Errorf("a missing folder must fail and keep %q, got %q, %v", target, e.dir, err)
	}
}

func TestJobFindsAttachedFiles(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"design.png", "my notes.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	e := New(&fakeMemory{}, &fakeStates{}, dir, nil, nil)

	job, err := e.Job(`@design.png build this screen @"my notes.txt"`)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(dir, "design.png"), filepath.Join(dir, "my notes.txt")}
	if job.Request != "build this screen" || !slices.Equal(job.Files, want) {
		t.Errorf("got request %q files %v", job.Request, job.Files)
	}
	if job, err := e.Job("write to me@example.com"); err != nil || len(job.Files) != 0 {
		t.Errorf("an @ inside a word is not a file: %v %v", job, err)
	}
	if _, err := e.Job("@missing.png build it"); err == nil || !strings.Contains(err.Error(), "could not find the file") {
		t.Errorf("a missing file must be reported, got %v", err)
	}
	if _, err := e.Job("@design.png"); err == nil {
		t.Error("files without a request must be refused")
	}
}

func TestOnlyThePlanReadsFilesWithAnAIThatCanReadThem(t *testing.T) {
	var ran, prompts []string
	blind := fakeAI{id: "blind", answer: "PLAN " + PlanMarker, ran: &ran, prompts: &prompts}
	seeing := seeingAI{fakeAI{id: "seeing", answer: "PLAN " + PlanMarker, ran: &ran, prompts: &prompts}}
	e := newEngine(&fakeMemory{}, &fakeStates{}, candidate(blind, "m", 5), router.Candidate{Provider: seeing, Runner: seeing, Model: catalog.Model{ID: "m", Name: "m", Speed: 3, Cost: 3, Quality: map[core.TaskType]int{"default": 1}}})
	job := NewJob("build this screen")
	job.Files = []string{`C:\pics\design.png`, `C:\pics\notes.txt`}

	if _, err := e.Run(context.Background(), job, core.TaskArchitecture, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Run(context.Background(), job, core.TaskImplement, io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(ran, ", "); got != "seeing/m, file design.png, file notes.txt, blind/m" {
		t.Errorf("ran %s, want the plan by the AI that reads images, and no files after it", got)
	}
	if !strings.Contains(prompts[0], `C:\pics\design.png`) || strings.Contains(prompts[1], "design.png") {
		t.Error("only the plan prompt must list the files")
	}
}

func TestPlanFailsWhenNoAICanReadTheFiles(t *testing.T) {
	var ran []string
	e := newEngine(&fakeMemory{}, &fakeStates{}, candidate(fakeAI{id: "blind", answer: "x", ran: &ran}, "m", 5))
	job := NewJob("summarize it")
	job.Files = []string{`C:\docs\report.pdf`}
	_, err := e.Run(context.Background(), job, core.TaskArchitecture, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "none of your AIs can read") || len(ran) != 0 {
		t.Errorf("got %v, ran %v", err, ran)
	}
}
