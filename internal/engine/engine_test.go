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
	commits  *bool
}

func (f *fakeMemory) Commits(context.Context, int64) (bool, bool, error) {
	return f.commits != nil, f.commits != nil && *f.commits, nil
}
func (f *fakeMemory) SetCommits(_ context.Context, _ int64, on bool) error {
	f.commits = &on
	return nil
}

type fakeGit struct{ messages *[]string }

func (f fakeGit) Repo(context.Context, string) bool { return f.messages != nil }

func (f fakeGit) Commit(_ context.Context, _, message string) (bool, error) {
	*f.messages = append(*f.messages, message)
	return true, nil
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
	return New(memory, states, fakeGit{&[]string{}}, "C:/project", candidates, nil)
}

func run(e *Engine, request string) (string, error) {
	var out strings.Builder
	_, err := e.Run(context.Background(), NewJob(request), core.TaskUnderstand, &out)
	return out.String(), err
}

func TestChoiceUsesConfigThenRank(t *testing.T) {
	var ran []string
	ai := fakeAI{id: "a", ran: &ran}
	e := New(&fakeMemory{}, &fakeStates{}, fakeGit{&[]string{}}, "C:/project",
		[]router.Candidate{candidate(ai, "weak", 2), candidate(ai, "mid", 3), candidate(ai, "strong", 5)},
		map[core.TaskType]core.Assignment{core.TaskBuild: {Provider: "a", Model: "weak"}})

	if c, _ := e.Choice(core.TaskBuild); c.Model.ID != "weak" {
		t.Errorf("build uses %s, want the one chosen in config", c.Model.ID)
	}
	if c, _ := e.Choice(core.TaskVerify); c.Model.ID != "strong" {
		t.Errorf("tests uses %s, want the best ranked", c.Model.ID)
	}
	if _, ok := newEngine(&fakeMemory{}, &fakeStates{}).Choice(core.TaskVerify); ok {
		t.Error("with no AI on there is no choice")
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

			usage, err := e.Run(tt.ctx, NewJob("fix the bug"), core.TaskUnderstand, io.Discard)

			if !errors.Is(err, tt.err) || len(memory.events) != 1 {
				t.Fatalf("err = %v with %d events, want %v with 1", err, len(memory.events), tt.err)
			}
			e0 := memory.events[0]
			if e0.Outcome != tt.want || e0.ProjectID != 7 || e0.Provider != "a" || e0.Model != "sonnet" || e0.TaskType != "understand" || !reflect.DeepEqual(e0.Usage, usage) {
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
		t.Errorf("first prompt = %q, want the note before the understand step", prompts[0])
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
	e := New(&fakeMemory{}, &fakeStates{}, fakeGit{&[]string{}}, dir, nil, nil)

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

func TestOnlyUnderstandReadsFilesWithAnAIThatCanReadThem(t *testing.T) {
	var ran, prompts []string
	blind := fakeAI{id: "blind", answer: "SPEC " + SpecMarker, ran: &ran, prompts: &prompts}
	seeing := seeingAI{fakeAI{id: "seeing", answer: "SPEC " + SpecMarker, ran: &ran, prompts: &prompts}}
	e := newEngine(&fakeMemory{}, &fakeStates{}, candidate(blind, "m", 5), router.Candidate{Provider: seeing, Runner: seeing, Model: catalog.Model{ID: "m", Name: "m", Speed: 3, Cost: 3, Quality: map[core.TaskType]int{"default": 1}}})
	job := NewJob("build this screen")
	job.Files = []string{`C:\pics\design.png`, `C:\pics\notes.txt`}

	if _, err := e.Run(context.Background(), job, core.TaskUnderstand, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Run(context.Background(), job, core.TaskBuild, io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(ran, ", "); got != "seeing/m, file design.png, file notes.txt, blind/m" {
		t.Errorf("ran %s, want understand done by the AI that reads images, and no files after it", got)
	}
	if !strings.Contains(prompts[0], `C:\pics\design.png`) || strings.Contains(prompts[1], "design.png") {
		t.Error("only the understand prompt must list the files")
	}
}

func TestUnderstandFailsWhenNoAICanReadTheFiles(t *testing.T) {
	var ran []string
	e := newEngine(&fakeMemory{}, &fakeStates{}, candidate(fakeAI{id: "blind", answer: "x", ran: &ran}, "m", 5))
	job := NewJob("summarize it")
	job.Files = []string{`C:\docs\report.pdf`}
	_, err := e.Run(context.Background(), job, core.TaskUnderstand, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "none of your AIs can read") || len(ran) != 0 {
		t.Errorf("got %v, ran %v", err, ran)
	}
}

func stepEngine(t *testing.T, memory *fakeMemory, git fakeGit, answers map[core.TaskType]string, ran, prompts *[]string) *Engine {
	var candidates []router.Candidate
	tasks := map[core.TaskType]core.Assignment{}
	for task, answer := range answers {
		ai := fakeAI{id: string(task), answer: answer, ran: ran, prompts: prompts}
		candidates = append(candidates, candidate(ai, "m", 3))
		tasks[task] = core.Assignment{Provider: ai.id, Model: "m"}
	}
	return New(memory, &fakeStates{}, git, t.TempDir(), candidates, tasks)
}

func runAll(t *testing.T, e *Engine, job *Job, from core.TaskType) {
	for task := from; task != ""; task = job.Next(task) {
		if _, err := e.Run(context.Background(), job, task, io.Discard); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSpecPathWaitsForApprovalThenBuildsVerifiesAndCloses(t *testing.T) {
	var ran, prompts []string
	memory := &fakeMemory{}
	e := stepEngine(t, memory, fakeGit{&[]string{}}, map[core.TaskType]string{
		core.TaskUnderstand: "1. Add index.html\nTASK: Create the page\nTASK: Add the styles\nCHECK: the page opens\nZEUS SPEC",
		core.TaskBuild:      "Created index.html",
		core.TaskVerify:     "PASS: the page opens",
		core.TaskClose:      "Hice una página.",
	}, &ran, &prompts)
	job := NewJob("make a page")

	runAll(t, e, job, core.TaskUnderstand)
	if job.Waiting != WaitApproval || job.Next(core.TaskUnderstand) != "" || strings.Join(job.Tasks, "|") != "Create the page|Add the styles" || strings.Join(job.Checks, "|") != "the page opens" {
		t.Fatalf("job = %+v, want a spec with tasks and checks waiting for approval", job)
	}
	saved, err := os.ReadFile(filepath.Join(e.dir, job.SpecFile))
	if err != nil || !strings.HasPrefix(string(saved), "Request:\nmake a page\n\n1. Add index.html") || !strings.HasPrefix(job.SpecFile, filepath.Join(".zeus", "specs")) || !strings.HasSuffix(job.SpecFile, "-make-a-page.md") {
		t.Errorf("spec file %q = %q, %v", job.SpecFile, saved, err)
	}

	job.Waiting = WaitNone
	runAll(t, e, job, core.TaskBuild)
	if got := strings.Join(ran, " "); got != "understand/m build/m build/m verify/m commands close/m" {
		t.Errorf("ran %s, want each step by its own AI and commands only to verify", got)
	}
	for i, want := range []string{"Do only this task now: Create the page\nWrite or update the test for it first", "These tasks are already done: Create the page", "The checks:\nthe page opens", "What the verify step reported:\nPASS: the page opens"} {
		if !strings.Contains(prompts[i+1], want) {
			t.Errorf("call %d prompt is missing %q:\n%s", i+2, want, prompts[i+1])
		}
	}
	if job.Passed != 1 || job.Failed != 0 || len(memory.events) != 5 || memory.events[1].TaskType != "build" {
		t.Errorf("job %+v events %+v", job, memory.events)
	}
	if len(memory.memories) != 1 || !strings.Contains(memory.memories[0].Content, "Result: Hice una página.") {
		t.Errorf("memories = %+v, want only the close step remembered", memory.memories)
	}
}

func TestShortPathBuildsInOneCallAndSkipsClose(t *testing.T) {
	var ran, prompts []string
	memory := &fakeMemory{}
	e := stepEngine(t, memory, fakeGit{&[]string{}}, map[core.TaskType]string{
		core.TaskUnderstand: "TASK: rename it\nTASK: update its test\nCHECK: the button says Send\nZEUS SHORT",
		core.TaskBuild:      "renamed",
		core.TaskVerify:     "PASS: the button says Send",
		core.TaskClose:      "never",
	}, &ran, &prompts)
	job := NewJob("rename the button")

	runAll(t, e, job, core.TaskUnderstand)

	if got := strings.Join(ran, " "); got != "understand/m build/m verify/m commands" {
		t.Errorf("ran %s, want one build call, no OK and no close", got)
	}
	if !strings.Contains(prompts[1], "do all its tasks now: rename it, update its test") || job.SpecFile != "" {
		t.Errorf("the build prompt must hold every task:\n%s", prompts[1])
	}
	if len(memory.memories) != 1 || !strings.Contains(memory.memories[0].Content, "PASS: the button says Send") {
		t.Errorf("memories = %+v, want the verify report remembered", memory.memories)
	}
}

func TestQuestionsWaitForTheUsersAnswers(t *testing.T) {
	var ran, prompts []string
	e := stepEngine(t, &fakeMemory{}, fakeGit{&[]string{}}, map[core.TaskType]string{core.TaskUnderstand: "Which color?\nZEUS QUESTIONS"}, &ran, &prompts)
	job := NewJob("make a page")
	runAll(t, e, job, core.TaskUnderstand)
	if job.Waiting != WaitAnswers || job.Next(core.TaskUnderstand) != "" {
		t.Fatalf("job = %+v, want it waiting for answers", job)
	}
	job.Feedback = "blue"
	runAll(t, e, job, core.TaskUnderstand)
	if !strings.Contains(prompts[1], "Your previous reply:\nWhich color?\n\nThe user replied:\nblue") || job.Feedback != "" {
		t.Errorf("prompt = %q, want the questions and the answers", prompts[1])
	}
}

func TestAnswerEndsTheJob(t *testing.T) {
	job := NewJob("what does main.go do?")
	job.finish(core.TaskUnderstand, "It starts the server.")
	if !job.Answered || job.Next(core.TaskUnderstand) != "" {
		t.Errorf("job = %+v, want it answered", job)
	}
}

func TestFailedChecksGoBackToBuildAtMostTwice(t *testing.T) {
	job := NewJob("make a page")
	job.finish(core.TaskUnderstand, "TASK: page\nCHECK: it opens\nZEUS SHORT")
	job.finish(core.TaskBuild, "done")
	var steps []core.TaskType
	for range 3 {
		job.finish(core.TaskVerify, "PASS: it has a title\nFAIL: it opens - 404")
		steps = append(steps, job.Next(core.TaskVerify))
		if job.Fixing && !strings.Contains(job.prompt(core.TaskBuild), "Fix the code so they pass") {
			t.Errorf("the fixing prompt must ask to fix the checks:\n%s", job.prompt(core.TaskBuild))
		}
		if job.Fixing {
			job.finish(core.TaskBuild, "fixed")
			steps = append(steps, job.Next(core.TaskBuild))
		}
	}
	want := []core.TaskType{core.TaskBuild, core.TaskVerify, core.TaskBuild, core.TaskVerify, ""}
	if !slices.Equal(steps, want) || job.Round != 2 || job.Done != 1 || job.Passed != 1 || job.Failed != 1 {
		t.Errorf("steps %v, job %+v", steps, job)
	}
}

func TestCommitsFollowTheProjectChoiceOrTheRequest(t *testing.T) {
	yes, no := true, false
	for _, tt := range []struct {
		name    string
		saved   *bool
		request string
		want    string
	}{
		{"project says yes", &yes, "", "Create the page, Add the styles|add the tests for the checks"},
		{"project says no", &no, "", ""},
		{"not asked yet", nil, "", ""},
		{"request says yes", &no, "COMMITS: yes", "Create the page, Add the styles|add the tests for the checks"},
		{"request says no", &yes, "COMMITS: no", ""},
	} {
		var ran, prompts, messages []string
		e := stepEngine(t, &fakeMemory{commits: tt.saved}, fakeGit{&messages}, map[core.TaskType]string{
			core.TaskUnderstand: "TASK: Create the page\nTASK: Add the styles\n" + tt.request + "\nZEUS SHORT",
			core.TaskBuild:      "done",
			core.TaskVerify:     "PASS: ok",
			core.TaskClose:      "ok",
		}, &ran, &prompts)
		runAll(t, e, NewJob("make a page"), core.TaskUnderstand)
		if got := strings.Join(messages, "|"); got != tt.want {
			t.Errorf("%s: committed %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestSetCommitsIsSavedForTheProject(t *testing.T) {
	memory := &fakeMemory{}
	e := newEngine(memory, &fakeStates{})
	if known, _, _ := e.Commits(context.Background()); known {
		t.Fatal("a new project has no answer yet")
	}
	e.SetCommits(context.Background(), true)
	if known, on, _ := e.Commits(context.Background()); !known || !on {
		t.Error("the answer must be saved")
	}
}

func TestEveryStepAnswersInTheRequestLanguage(t *testing.T) {
	job := NewJob("cambiá el color")
	job.finish(core.TaskUnderstand, "TASK: color\nCHECK: es amarillo\nZEUS SPEC")
	for _, task := range core.TaskTypes {
		if !strings.Contains(job.prompt(task), "including your progress notes, in the language of the request.\n\nThe request:\ncambiá el color") {
			t.Errorf("the %s prompt must ask for the request's language", task)
		}
	}
}

func TestCommitErrorIsOneLine(t *testing.T) {
	var out strings.Builder
	e := newEngine(&fakeMemory{commits: new(bool)}, &fakeStates{})
	e.git = failingGit{}
	job := NewJob("x")
	on := true
	job.Commits = &on
	e.commit(context.Background(), 7, job, "x", &out)
	if out.String() != "\n\nZeus could not commit: fatal: not a git repository\n" {
		t.Errorf("out = %q", out.String())
	}
}

type failingGit struct{}

func (failingGit) Repo(context.Context, string) bool { return true }

func (failingGit) Commit(context.Context, string, string) (bool, error) {
	return false, errors.New("fatal: not a git repository\n")
}

func TestNoGitMeansNoQuestionAndNoCommits(t *testing.T) {
	yes := true
	var ran, prompts []string
	e := stepEngine(t, &fakeMemory{commits: &yes}, fakeGit{}, map[core.TaskType]string{
		core.TaskUnderstand: "TASK: rename it\nCOMMITS: yes\nZEUS SHORT",
		core.TaskBuild:      "done",
		core.TaskVerify:     "PASS: ok",
	}, &ran, &prompts)
	if known, on, _ := e.Commits(context.Background()); !known || on {
		t.Error("a folder without git needs no answer and never commits")
	}
	runAll(t, e, NewJob("rename it"), core.TaskUnderstand)
}

func TestQuestionsCarryTheirOptions(t *testing.T) {
	job := NewJob("add an ODD section")
	job.finish(core.TaskUnderstand, "I need two answers.\nQUESTION: Which ODD?\nOPTION: Outcome-Driven Development\nOPTION: Observability-Driven Development\nQUESTION: Where does it go?\nZEUS QUESTIONS")
	want := []Question{
		{Text: "Which ODD?", Options: []string{"Outcome-Driven Development", "Observability-Driven Development"}},
		{Text: "Where does it go?"},
	}
	if job.Waiting != WaitAnswers || !reflect.DeepEqual(job.Questions, want) {
		t.Errorf("questions = %+v, want %+v", job.Questions, want)
	}
	if !strings.Contains(job.prompt(core.TaskUnderstand), "starting with \"OPTION: \"") {
		t.Error("the understand prompt must ask for options")
	}
}
