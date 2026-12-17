package ui

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"zeusai/internal/catalog"
	"zeusai/internal/core"
	"zeusai/internal/engine"
	"zeusai/internal/ports"
	"zeusai/internal/router"
)

type fakeProvider struct{ name string }

func (f fakeProvider) ID() string                 { return f.name }
func (f fakeProvider) Name() string               { return f.name }
func (f fakeProvider) Website() string            { return "" }
func (f fakeProvider) DefaultAccess() core.Access { return core.AccessUnknown }
func (f fakeProvider) Detect(context.Context) (string, error) {
	return "", nil
}

type fakeTasks struct {
	err    error
	plan   bool
	ran    *[]core.TaskType
	memory *[]core.Memory
	noAI   bool
}

func (f fakeTasks) Remember(_ context.Context, note string) error {
	*f.memory = append(*f.memory, core.Memory{Kind: core.MemoryNote, Content: note, CreatedAt: time.Date(2026, 12, 17, 9, 5, 0, 0, time.Local)})
	return nil
}

func (f fakeTasks) Memories(context.Context) ([]core.Memory, error) { return *f.memory, nil }

func (f fakeTasks) Forget(context.Context) error {
	*f.memory = nil
	return nil
}

func (f fakeTasks) Choice(task core.TaskType) (router.Option, bool) {
	provider, model := "Copilot CLI", "Copilot"
	if task == core.TaskArchitecture {
		provider, model = "Claude Code", "Claude Opus"
	}
	return router.Option{Candidate: router.Candidate{Provider: fakeProvider{provider}, Model: catalog.Model{Name: model}}}, !f.noAI
}

func (f fakeTasks) Run(_ context.Context, job *engine.Job, task core.TaskType, out io.Writer) (core.Usage, error) {
	*f.ran = append(*f.ran, task)
	if f.err != nil {
		return core.Usage{}, f.err
	}
	if task == core.TaskArchitecture {
		job.Answered, job.Plan, job.Tasks = !f.plan, "the plan", []string{"Create the page", "Add the styles"}
	}
	out.(ports.ActivityWriter).Activity("Reading index.html")
	_, err := io.WriteString(out, "answer to "+job.Request+" ("+string(task)+")")
	if task == core.TaskImplement {
		job.Done++
	}
	return core.Usage{InputTokens: 1200, OutputTokens: 80}, err
}

func (f fakeTasks) Usage(context.Context) (engine.Report, error) {
	return engine.Report{
		Today:   []core.UsageTotal{{Provider: "claude", Tasks: 2, InputTokens: 150, OutputTokens: 15}},
		Week:    []core.UsageTotal{{Provider: "claude", Tasks: 5, InputTokens: 900, OutputTokens: 40}},
		Windows: []core.PlanWindow{{Provider: "claude", Name: "5-hour", Used: 0.66, ResetAt: time.Now().Add(time.Hour)}},
	}, nil
}

func testApp(tasks Tasks) *app {
	a := newApp(context.Background(), AppInfo{
		Version: "0.1.0-dev", Folder: `C:\projects\shop`, Tasks: tasks,
		Providers: []ProviderRow{
			{ID: "claude", Name: "Claude Code", State: core.ProviderState{Status: core.StatusReady}},
			{Name: "Gemini CLI", Website: "geminicli.com", State: core.ProviderState{Status: core.StatusNotFound}},
		},
	})
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	return a
}

func pressKeys(a *app, keys ...tea.KeyType) {
	for _, k := range keys {
		a.Update(tea.KeyMsg{Type: k})
	}
}

func submit(a *app, prompt string) {
	a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(prompt)})
	pressKeys(a, tea.KeyEnter)
}

func finish(a *app) {
	for a.running {
		a.Update(<-a.msgs)
	}
}

func TestQuestionIsAnsweredInOneStep(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran})

	submit(a, "explain the project")
	finish(a)

	if len(ran) != 1 || a.approving || a.job != nil {
		t.Errorf("ran %v; a question must be answered by the planning step alone", ran)
	}
	view := plain(a.View())
	for _, want := range []string{"███████╗", "AI task router  0.1.0-dev", `project shop  C:\projects\shop`, "Type what you want done in shop", "> explain the project", "Claude Code  model: Claude Opus  step: plan or answer", "answer to explain the project (architecture)", "Claude Code"} {
		if !strings.Contains(view, want) {
			t.Errorf("view is missing %q", want)
		}
	}
	if strings.Contains(view, "Gemini CLI") {
		t.Error("AIs that are not ready must not be listed")
	}
	if !strings.Contains(view, "Took ") || !strings.Contains(view, "1200 tokens in · 80 tokens out") {
		t.Error("the answer does not say how long it took and the tokens it used")
	}
}

func TestChangeWaitsForApprovalThenBuilds(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran, plan: true})

	submit(a, "make a page")
	finish(a)
	if len(ran) != 1 || !a.approving || !strings.Contains(plain(a.View()), "Press Enter to build this plan") {
		t.Fatalf("ran %v; a plan must wait for the user", ran)
	}

	pressKeys(a, tea.KeyEnter)
	finish(a)

	want := []core.TaskType{core.TaskArchitecture, core.TaskImplement, core.TaskImplement, core.TaskTests, core.TaskExplain}
	if !slices.Equal(ran, want) || a.approving || a.job != nil {
		t.Errorf("ran %v, want %v and then nothing pending", ran, want)
	}
	history := plain(a.log.String())
	for _, want := range []string{"step: implement  task 1 of 2: Create the page", "task 2 of 2: Add the styles", "answer to make a page (tests)", "step: explain"} {
		if !strings.Contains(history, want) {
			t.Errorf("history is missing %q", want)
		}
	}
}

func TestTypingChangesThePlan(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran, plan: true})
	submit(a, "make a page")
	finish(a)

	submit(a, "make it blue")

	if a.job == nil || a.job.Feedback != "make it blue" || a.job.Request != "make a page" {
		t.Fatalf("job = %+v, want the same request with the changes", a.job)
	}
	finish(a)
	if len(ran) != 2 || ran[1] != core.TaskArchitecture || !a.approving {
		t.Errorf("ran %v; the plan must be made again and wait for approval", ran)
	}
}

func TestEscCancelsThePlan(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran, plan: true})
	submit(a, "make a page")
	finish(a)

	_, cmd := a.Update(tea.KeyMsg{Type: tea.KeyEsc})

	if cmd != nil || a.approving || a.job != nil || !strings.Contains(plain(a.View()), "Plan cancelled.") {
		t.Error("Esc must cancel the plan and stay on the main screen")
	}
	if pressKeys(a, tea.KeyEnter); len(ran) != 1 {
		t.Error("Enter after cancelling must not build anything")
	}
}

func plain(s string) string { return ansi.Strip(s) }

func TestWelcomeTellsWhatToDo(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran})
	view := plain(a.View())
	for _, want := range []string{"Type what you want done in shop", "Commands: /usage what you used", "you approve the plan"} {
		if !strings.Contains(view, want) {
			t.Errorf("welcome is missing %q", want)
		}
	}
}

func TestAppShowsTaskError(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran, err: errors.New("claude: exit status 1")})

	submit(a, "fix the bug")
	finish(a)

	if !strings.Contains(a.View(), "claude: exit status 1") {
		t.Error("the error is not shown")
	}
}

func TestAppWithoutProvider(t *testing.T) {
	a := testApp(nil)
	submit(a, "fix")

	if a.running {
		t.Error("a task started with no provider")
	}
	for _, want := range []string{"No AI is ready", "Gemini CLI       geminicli.com", "choose config"} {
		if !strings.Contains(a.View(), want) {
			t.Errorf("the guide is missing %q", want)
		}
	}
}

func TestEscGoesBackAndCtrlCQuits(t *testing.T) {
	a := testApp(nil)
	_, cmd := a.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd == nil || a.quit {
		t.Error("Esc with nothing running must leave for the start screen, not quit Zeus")
	}

	a = testApp(nil)
	pressKeys(a, tea.KeyCtrlC)
	if !a.quit {
		t.Error("Ctrl+C must quit Zeus")
	}
}

func TestUnknownCommandIsNotATask(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran})

	submit(a, "/config")

	if a.running || len(ran) > 0 || !strings.Contains(plain(a.View()), "Unknown command") {
		t.Error("an unknown /command must be explained, not sent to an AI")
	}
}

func TestScrollingUpStaysWhileOutputArrives(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran})
	for range 30 {
		a.log.WriteString("line\n")
	}
	a.refresh()

	pressKeys(a, tea.KeyUp, tea.KeyUp)
	offset := a.output.YOffset
	a.Update(tickMsg{})
	a.log.WriteString("more output\n")
	a.refresh()

	if a.output.YOffset != offset {
		t.Errorf("view moved from %d to %d while the user was reading above", offset, a.output.YOffset)
	}
}

func TestUsageCommand(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran})

	submit(a, "/usage")

	view := plain(a.View())
	for _, want := range []string{"Usage", "today          2 tasks · 150 tokens in · 15 tokens out", "last 7 days    5 tasks", "5-hour plan    66% used, renews"} {
		if !strings.Contains(view, want) {
			t.Errorf("usage is missing %q", want)
		}
	}
	if len(ran) > 0 {
		t.Error("/usage must not run a task")
	}
}

func TestMemoryCommands(t *testing.T) {
	var ran []core.TaskType
	memory := []core.Memory{{Kind: core.MemorySummary, Content: "Task: add login\nDone by: Claude Code", CreatedAt: time.Date(2026, 12, 17, 9, 0, 0, 0, time.Local)}}
	a := testApp(fakeTasks{ran: &ran, memory: &memory})

	submit(a, "/remember Use tabs.")
	submit(a, "/memory")

	view := plain(a.View())
	for _, want := range []string{"Remembered.", "What Zeus remembers about shop", "Dec 17 09:00  task  add login", "Dec 17 09:05  note  Use tabs."} {
		if !strings.Contains(view, want) {
			t.Errorf("view is missing %q", want)
		}
	}

	submit(a, "/forget")
	submit(a, "/memory")
	if len(memory) != 2 {
		t.Fatal("/forget must ask before deleting; anything else in between cancels it")
	}
	submit(a, "/forget")
	submit(a, "/forget")
	if len(memory) != 0 || !strings.Contains(plain(a.View()), "Zeus forgot everything about shop.") {
		t.Errorf("memory = %+v after confirming /forget", memory)
	}
	if len(ran) > 0 {
		t.Error("memory commands must not run a task")
	}
}

func TestActivityShowsWhileTheAIWorks(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran})
	submit(a, "explain the project")

	if view := plain(a.View()); !strings.Contains(view, "plan or answer   Claude Opus") || !strings.Contains(view, "Thinking  0s") || !strings.Contains(view, "○ implement") {
		t.Errorf("a step that just started must show the steps, thinking:\n%s", view)
	}
	a.Update(<-a.msgs)
	if view := plain(a.View()); !strings.Contains(view, "Reading index.html") {
		t.Errorf("the activity is not shown:\n%s", view)
	}
	finish(a)
	if view := plain(a.View()); strings.Contains(view, "Reading index.html") || strings.Contains(view, "Thinking") {
		t.Error("the activity must go away when the step ends")
	}
}

func TestStepsAreCheckedOffAsTheyFinish(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran, plan: true})
	submit(a, "make a page")
	finish(a)

	view := plain(a.View())
	if !strings.Contains(view, "✓ plan or answer   Claude Opus  0s") || !strings.Contains(view, "○ implement        Copilot  waiting for your OK") {
		t.Errorf("after the plan, it must be checked and the next step wait for the user:\n%s", view)
	}

	pressKeys(a, tea.KeyEnter)
	finish(a)

	view = plain(a.View())
	for _, step := range []string{"✓ plan or answer", "✓ implement", "     ✓ Create the page", "     ✓ Add the styles", "✓ tests", "✓ explain"} {
		if !strings.Contains(view, step) {
			t.Errorf("the finished list is missing %q:\n%s", step, view)
		}
	}
}

func TestFailedStepIsMarked(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran, err: errors.New("down")})
	submit(a, "make a page")
	finish(a)

	if view := plain(a.View()); !strings.Contains(view, "✗ plan or answer") || a.job != nil {
		t.Errorf("a failed step must be marked and the request end:\n%s", view)
	}
}

func TestRunningTaskShowsWhatTheAIDoes(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran, plan: true})
	submit(a, "make a page")
	finish(a)
	pressKeys(a, tea.KeyEnter)
	a.Update(<-a.msgs)

	view := plain(a.View())
	if !strings.Contains(view, "     ⠋ Create the page") || !strings.Contains(view, "         Reading index.html") {
		t.Errorf("the running task must show what the AI does under it:\n%s", view)
	}
	if !strings.Contains(view, "     ○ Add the styles") {
		t.Errorf("the next task must wait:\n%s", view)
	}
}

func TestStepWithoutAIUsesTheStepName(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran, noAI: true})
	submit(a, "make a page")

	if a.running || len(ran) != 0 || !strings.Contains(plain(a.log.String()), "No AI that is on can do the plan or answer step") {
		t.Errorf("a step with no AI must say so by its name:\n%s", plain(a.log.String()))
	}
}
