package ui

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"zeusai/internal/catalog"
	"zeusai/internal/core"
	"zeusai/internal/engine"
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

// fakeTasks plans two options, best first, and records which one ran.
type fakeTasks struct {
	err error
	ran *router.Option
}

func (f fakeTasks) Plan(prompt string) engine.Plan {
	option := func(provider, model string) router.Option {
		return router.Option{Candidate: router.Candidate{Provider: fakeProvider{provider}, Model: catalog.Model{Name: model}}}
	}
	return engine.Plan{Prompt: prompt, TaskType: core.TaskDebug, Options: []router.Option{
		option("Copilot CLI", "Claude Sonnet 5.5"),
		option("Claude Code", "Claude Sonnet"),
	}}
}

func (f fakeTasks) Run(_ context.Context, plan engine.Plan, choice router.Option, out io.Writer) (core.Usage, error) {
	*f.ran = choice
	if f.err != nil {
		return core.Usage{}, f.err
	}
	_, err := io.WriteString(out, "answer to "+plan.Prompt)
	return core.Usage{InputTokens: 1200, OutputTokens: 80}, err
}

func testApp(tasks Tasks) *app {
	a := newApp(context.Background(), AppInfo{
		Version: "0.1.0-dev", Tasks: tasks,
		Providers: []ProviderRow{
			{Name: "Claude Code", State: core.ProviderState{Status: core.StatusReady}},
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

// submit types prompt and presses Enter.
func submit(a *app, prompt string) {
	a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(prompt)})
	pressKeys(a, tea.KeyEnter)
}

// finish feeds the running task's messages back until it ends.
func finish(a *app) {
	for a.running {
		a.Update(<-a.msgs)
	}
}

func TestTaskRunsWithTheChosenAI(t *testing.T) {
	var ran router.Option
	a := testApp(fakeTasks{ran: &ran})

	submit(a, "fix the bug")
	finish(a)

	if ran.Provider.Name() != "Copilot CLI" {
		t.Errorf("ran %s, want the first option", ran.Provider.Name())
	}
	view := plain(a.View())
	for _, want := range []string{"███████╗", "AI task router  0.1.0-dev", "Copilot CLI  model: Claude Sonnet 5.5  task: debug", "answer to fix the bug", "Claude Code"} {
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

// plain removes colors, so tests can match the text.
func plain(s string) string { return ansi.Strip(s) }

func TestWelcomeTellsWhatToDo(t *testing.T) {
	var ran router.Option
	a := testApp(fakeTasks{ran: &ran})
	view := plain(a.View())
	for _, want := range []string{"Type what you want done", "explain this project", "chosen for it in config"} {
		if !strings.Contains(view, want) {
			t.Errorf("welcome is missing %q", want)
		}
	}
}

func TestModelLetsTheUserChooseForTheNextTask(t *testing.T) {
	var ran router.Option
	a := testApp(fakeTasks{ran: &ran})

	submit(a, "/model")
	submit(a, "fix the bug")
	if a.running || len(a.choices) != 2 {
		t.Fatal("after /model the task must wait for the user's choice")
	}
	pressKeys(a, tea.KeyDown, tea.KeyEnter)
	finish(a)
	if ran.Provider.Name() != "Claude Code" {
		t.Errorf("ran %s, want the one chosen", ran.Provider.Name())
	}

	submit(a, "fix it again")
	finish(a)
	if ran.Provider.Name() != "Copilot CLI" {
		t.Error("/model must only apply to the next task")
	}
}

func TestEscCancelsTheChoice(t *testing.T) {
	var ran router.Option
	a := testApp(fakeTasks{ran: &ran})

	submit(a, "/model")
	submit(a, "fix the bug")
	pressKeys(a, tea.KeyEsc)

	if len(a.choices) > 0 || a.running || ran.Provider != nil {
		t.Error("Esc must cancel the choice without running")
	}
}

func TestAppShowsTaskError(t *testing.T) {
	var ran router.Option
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
	var ran router.Option
	a := testApp(fakeTasks{ran: &ran})

	submit(a, "/config")

	if a.running || ran.Provider != nil || !strings.Contains(plain(a.View()), "Unknown command") {
		t.Error("an unknown /command must be explained, not sent to an AI")
	}
}

func TestScrollingUpStaysWhileOutputArrives(t *testing.T) {
	var ran router.Option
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
