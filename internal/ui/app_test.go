package ui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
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
	err     error
	plan    bool
	short   bool
	ran     *[]core.TaskType
	memory  *[]core.Memory
	noAI    bool
	commits *string
	asks    bool
	heard   *[]string
	undone  *int
}

func (f fakeTasks) Changes(context.Context) ([]string, error) {
	if f.undone == nil {
		return nil, errors.New("there is nothing to undo")
	}
	return []string{"index.html", "main.go"}, nil
}

func (f fakeTasks) Undo(context.Context) error {
	*f.undone++
	return nil
}

func (f fakeTasks) Commits(context.Context) (bool, bool, error) {
	if f.commits == nil {
		return true, false, nil
	}
	return *f.commits != "", *f.commits == "yes", nil
}

func (f fakeTasks) SetCommits(_ context.Context, on bool) error {
	*f.commits = map[bool]string{true: "yes", false: "no"}[on]
	return nil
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
	if task == core.TaskUnderstand {
		provider, model = "Claude Code", "Claude Opus"
	}
	return router.Option{Candidate: router.Candidate{Provider: fakeProvider{provider}, Model: catalog.Model{Name: model}}}, !f.noAI
}

func (f fakeTasks) Run(_ context.Context, job *engine.Job, task core.TaskType, out io.Writer) (core.Usage, error) {
	*f.ran = append(*f.ran, task)
	if f.err != nil {
		return core.Usage{}, f.err
	}
	if task == core.TaskUnderstand {
		job.Answered, job.Spec, job.Tasks, job.Checks = !f.plan && !f.short, "the plan", []string{"Create the page", "Add the styles"}, []string{"the page opens"}
		if f.plan {
			job.Waiting = engine.WaitApproval
		}
		job.Short = f.short
		if f.asks && job.Feedback == "" {
			job.Answered, job.Waiting = false, engine.WaitAnswers
			job.Questions = []engine.Question{{Text: "Which ODD?", Options: []string{"Outcome-Driven", "Observability-Driven"}}, {Text: "Where does it go?"}}
		}
		if f.heard != nil && job.Feedback != "" {
			*f.heard = append(*f.heard, job.Feedback)
		}
	}
	if task == core.TaskVerify {
		job.Passed = 1
	}
	out.(ports.ActivityWriter).Activity("Reading index.html")
	_, err := io.WriteString(out, "answer to "+job.Request+" ("+string(task)+")")
	if task == core.TaskBuild {
		job.Done++
		if job.Short {
			job.Done = len(job.Tasks)
		}
	}
	return core.Usage{InputTokens: 1200, OutputTokens: 80}, err
}

func (f fakeTasks) Job(request string) (*engine.Job, error) {
	if strings.Contains(request, "@missing") {
		return nil, errors.New("could not find the file missing.png")
	}
	return engine.NewJob(request), nil
}

func (f fakeTasks) Move(dir string) (string, error) {
	if dir == `C:\missing` {
		return "", errors.New("could not open the folder C:\\missing")
	}
	return dir, nil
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
			{Name: "Codex CLI", Website: "chatgpt.com/codex", State: core.ProviderState{Status: core.StatusNotFound}},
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

	if len(ran) != 1 || (a.waiting() == engine.WaitApproval) || a.job != nil {
		t.Errorf("ran %v; a question must be answered by the understand step alone", ran)
	}
	view := plain(a.View())
	for _, want := range []string{`project shop  C:\projects\shop`, "Claude Code", "Type what you want done in shop", "▌ You", "▌ explain the project", "▌ Zeus", "▌ Claude Code · Claude Opus · understand", "▌ answer to explain the project (understand)"} {
		if !strings.Contains(view, want) {
			t.Errorf("view is missing %q", want)
		}
	}
	if strings.Contains(view, "Codex CLI") {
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
	if len(ran) != 1 || !(a.waiting() == engine.WaitApproval) || !strings.Contains(plain(a.View()), "Build this spec?") {
		t.Fatalf("ran %v; a spec must wait for the user", ran)
	}

	pressKeys(a, tea.KeyEnter)
	finish(a)

	want := []core.TaskType{core.TaskUnderstand, core.TaskBuild, core.TaskBuild, core.TaskVerify, core.TaskClose}
	if !slices.Equal(ran, want) || (a.waiting() == engine.WaitApproval) || a.job != nil {
		t.Errorf("ran %v, want %v and then nothing pending", ran, want)
	}
	history := plain(a.log.render(100))
	for _, want := range []string{"build  task 1 of 2: Create the page", "task 2 of 2: Add the styles", "answer to make a page (verify)", "Copilot · close"} {
		if !strings.Contains(history, want) {
			t.Errorf("history is missing %q", want)
		}
	}
}

func TestTypingChangesTheSpec(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran, plan: true})
	submit(a, "make a page")
	finish(a)

	submit(a, "make it blue")

	if a.job == nil || a.job.Feedback != "make it blue" || a.job.Request != "make a page" {
		t.Fatalf("job = %+v, want the same request with the changes", a.job)
	}
	finish(a)
	if len(ran) != 2 || ran[1] != core.TaskUnderstand || !(a.waiting() == engine.WaitApproval) {
		t.Errorf("ran %v; the spec must be made again and wait for approval", ran)
	}
}

func TestEscCancelsTheSpec(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran, plan: true})
	submit(a, "make a page")
	finish(a)

	_, cmd := a.Update(tea.KeyMsg{Type: tea.KeyEsc})

	if cmd != nil || (a.waiting() == engine.WaitApproval) || a.job != nil || !strings.Contains(plain(a.View()), "Request cancelled.") {
		t.Error("Esc must cancel the spec and stay on the main screen")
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
	for _, want := range []string{"Type what you want done in shop", "you approve the spec"} {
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
	for _, want := range []string{"No AI is ready", "Codex CLI        chatgpt.com/codex", "choose config"} {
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
		a.log.note("line")
	}
	a.refresh()

	pressKeys(a, tea.KeyPgUp)
	offset := a.output.YOffset
	a.Update(tickMsg{})
	a.log.note("more output")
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

	if view := plain(a.View()); !strings.Contains(view, "understand       Claude Opus") || !strings.Contains(view, "Thinking  0s") || !strings.Contains(view, "○ build") {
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
	if !strings.Contains(view, "✓ understand       Claude Opus  0s") || !strings.Contains(view, "○ build            Copilot  waiting for your OK") {
		t.Errorf("after the spec, understand must be checked and the next step wait for the user:\n%s", view)
	}

	pressKeys(a, tea.KeyEnter)
	finish(a)

	view = plain(a.View())
	for _, step := range []string{"✓ understand", "✓ build", "     ✓ Create the page", "     ✓ Add the styles", "✓ verify", "✓ close"} {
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

	if view := plain(a.View()); !strings.Contains(view, "✗ understand") || a.job != nil {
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

	if a.running || len(ran) != 0 || !strings.Contains(plain(a.log.render(100)), "No AI that is on can do the understand step") {
		t.Errorf("a step with no AI must say so by its name:\n%s", plain(a.log.render(100)))
	}
}

func TestMoveChangesTheProject(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran})
	submit(a, `/move "C:\Users\facu\my site"`)

	view := plain(a.View())
	if a.info.Folder != `C:\Users\facu\my site` || !strings.Contains(view, "Now working in my site") || !strings.Contains(view, "project my site") || len(ran) != 0 {
		t.Errorf("folder %q; the header and the log must show the new project:\n%s", a.info.Folder, view)
	}

	submit(a, `/move C:\missing`)
	if a.info.Folder != `C:\Users\facu\my site` || !strings.Contains(plain(a.View()), "could not open the folder") {
		t.Error("a missing folder must keep the project and say why")
	}
}

func TestMoveWaitsForTheRequest(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran, plan: true})
	submit(a, "make a page")
	finish(a)
	submit(a, `/move C:\other`)

	if a.info.Folder == `C:\other` || !strings.Contains(plain(a.View()), "Finish or cancel the request first") {
		t.Error("moving must wait until the plan is built or cancelled")
	}
}

func TestClearCleansTheScreen(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran})
	submit(a, "explain the project")
	finish(a)
	a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/clear")})
	_, cmd := a.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil || fmt.Sprintf("%T", cmd()) != "tea.clearScreenMsg" {
		t.Error("clear must redraw the whole terminal")
	}

	view := plain(a.View())
	if strings.Contains(view, "answer to explain the project") || strings.Contains(view, "/clear") {
		t.Errorf("clear must empty the answers:\n%s", view)
	}
	for _, want := range []string{"███████╗", "AI task router  0.1.0-dev", "Claude Code", "Type what you want done in shop"} {
		if !strings.Contains(view, want) {
			t.Errorf("clear must go back to the starting screen, missing %q:\n%s", want, view)
		}
	}
}

func TestScrollbarShowsWhereYouAreAndScrollsWhenClicked(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran})
	submit(a, "/usage")
	for i := range 100 {
		a.log.note(fmt.Sprintf("line %d", i))
	}
	a.refresh()
	bar := a.output.Width
	press := func(row int) {
		a.Update(tea.MouseMsg{X: bar, Y: row, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	}
	drag := func(x, row int) {
		a.Update(tea.MouseMsg{X: x, Y: row, Button: tea.MouseButtonLeft, Action: tea.MouseActionMotion})
	}
	release := func() {
		a.Update(tea.MouseMsg{X: bar, Y: 0, Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease})
	}

	if !strings.HasSuffix(strings.Join(strings.Split(plain(a.scrollbar()), "\n"), ""), "┃") {
		t.Fatal("at the bottom the thumb must be at the end of the bar")
	}

	top, size := a.thumb()
	offset := a.output.YOffset
	press(top + size - 1)
	if a.output.YOffset != offset {
		t.Errorf("pressing the yellow part must not jump, offset %d -> %d", offset, a.output.YOffset)
	}
	drag(bar-6, top+size-1-3)
	if moved, _ := a.thumb(); moved != top-3 {
		t.Errorf("dragging 3 rows up must move the thumb 3 rows, from %d to %d", top, moved)
	}
	release()
	drag(bar, 0)
	if moved, _ := a.thumb(); moved != top-3 {
		t.Error("after letting go, moving the pointer must not scroll")
	}

	press(0)
	if a.output.YOffset != 0 {
		t.Errorf("pressing the bar above the yellow part must jump there, offset %d", a.output.YOffset)
	}
	drag(bar, a.output.Height+5)
	if !a.output.AtBottom() {
		t.Error("dragging below the bar must go to the bottom")
	}
	release()
}

func TestScrollbarIsEmptyWhenEverythingFits(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran})
	if strings.TrimSpace(plain(a.scrollbar())) != "" {
		t.Error("with nothing to scroll the bar must be empty")
	}
}

func TestLogoStartsTheConversationAndScrollsWithIt(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran})
	submit(a, "explain the project")
	finish(a)
	if view := plain(a.View()); !strings.Contains(view, "███████╗") || !strings.Contains(view, "answer to explain the project") {
		t.Errorf("after the first request the logo must still be there:\n%s", view)
	}
	for i := range 60 {
		a.log.note(fmt.Sprintf("line %d", i))
	}
	a.refresh()
	if strings.Contains(plain(a.View()), "███████╗") {
		t.Error("a long conversation must push the logo up")
	}
	a.output.GotoTop()
	if !strings.Contains(plain(a.View()), "███████╗") {
		t.Error("scrolling to the top must show the logo")
	}
}

func TestInputGrowsUpToFourLines(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran})
	height := lipgloss.Height(a.View())
	for _, r := range strings.Repeat("palabra ", 30) {
		a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	if a.input.Height() != 3 || lipgloss.Height(a.View()) != height {
		t.Errorf("input is %d lines, screen %d tall (was %d); want 3 lines and the same screen height", a.input.Height(), lipgloss.Height(a.View()), height)
	}
	for _, r := range strings.Repeat("palabra ", 60) {
		a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	if a.input.Height() != maxInputLines || lipgloss.Height(a.View()) != height {
		t.Errorf("input is %d lines, want at most %d with the screen the same height", a.input.Height(), maxInputLines)
	}
	submit(a, "")
	if a.input.Height() != 1 {
		t.Error("after sending, the input must go back to one line")
	}
}

func TestLongMessageKeepsItsBar(t *testing.T) {
	var h history
	h.add(yours, "", strings.Repeat("palabra ", 40))
	for _, line := range strings.Split(plain(h.render(60)), "\n") {
		if !strings.HasPrefix(line, "▌ ") || len([]rune(line)) > 60 {
			t.Errorf("line %q must keep the bar and fit in 60", line)
		}
	}
}

func TestZeusNamesTheAnswerOnceAboveEveryAI(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran, plan: true})
	submit(a, "make a page")
	finish(a)
	pressKeys(a, tea.KeyEnter)
	finish(a)

	history := plain(a.log.render(100))
	if strings.Count(history, "▌ Zeus") != 1 || strings.Count(history, "▌ You") != 1 {
		t.Errorf("one request must show You once and Zeus once:\n%s", history)
	}
	for _, ai := range []string{"▌ Claude Code · Claude Opus · understand", "▌ Copilot CLI · Copilot · build", "▌ Copilot CLI · Copilot · verify", "▌ Copilot CLI · Copilot · close"} {
		if !strings.Contains(history, ai) {
			t.Errorf("missing %q:\n%s", ai, history)
		}
	}
}

func TestUpBringsBackEarlierMessages(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran})
	submit(a, "/usage")
	submit(a, "/clear")

	pressKeys(a, tea.KeyUp)
	if a.input.Value() != "/clear" {
		t.Errorf("Up gave %q, want the last message", a.input.Value())
	}
	pressKeys(a, tea.KeyUp, tea.KeyUp)
	if a.input.Value() != "/usage" {
		t.Errorf("Up again gave %q, want the first message and to stop there", a.input.Value())
	}
	pressKeys(a, tea.KeyDown, tea.KeyDown)
	if a.input.Value() != "" {
		t.Errorf("Down past the last gave %q, want an empty box", a.input.Value())
	}
}

type fakeClipboard struct{ text *string }

func (f fakeClipboard) Copy(text string) error {
	*f.text = text
	return nil
}

func TestCopyTakesTheLastAnswer(t *testing.T) {
	var ran []core.TaskType
	var copied string
	a := testApp(fakeTasks{ran: &ran})
	a.info.Clipboard = fakeClipboard{&copied}
	submit(a, "/copy")
	if copied != "" || !strings.Contains(plain(a.View()), "There is no answer to copy yet") {
		t.Error("with no answer, copy must say so")
	}
	submit(a, "explain the project")
	finish(a)
	submit(a, "/copy")
	if copied != "answer to explain the project (understand)" || !strings.Contains(plain(a.View()), "Copied the last answer") {
		t.Errorf("copied %q, want the answer text alone", copied)
	}
}

func TestScreenFitsANarrowTerminal(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran})
	for _, size := range [][2]int{{70, 18}, {50, 15}, {120, 40}} {
		a.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		view := a.View()
		if w, h := lipgloss.Width(view), lipgloss.Height(view); w > size[0] || h > size[1] {
			t.Errorf("in a %dx%d window the screen is %dx%d:\n%s", size[0], size[1], w, h, plain(view))
		}
	}
}

func TestMissingFileIsReportedAndNothingRuns(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran})
	submit(a, "@missing.png build this")
	if a.job != nil || len(ran) != 0 || !strings.Contains(plain(a.View()), "could not find the file missing.png") {
		t.Errorf("a missing file must be shown and stop the request, ran %v:\n%s", ran, plain(a.View()))
	}
}

type fakePicker struct{ files []string }

func (f fakePicker) Pick() ([]string, error) { return f.files, nil }

type jobRequests struct {
	fakeTasks
	requests *[]string
}

func (j jobRequests) Job(request string) (*engine.Job, error) {
	*j.requests = append(*j.requests, request)
	return j.fakeTasks.Job(request)
}

func clickAt(a *app, x, y int) tea.Cmd {
	_, cmd := a.Update(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	return cmd
}

func TestPlusAddsFilesAsChipsThatCanBeRemoved(t *testing.T) {
	var ran []core.TaskType
	var requests []string
	a := testApp(jobRequests{fakeTasks{ran: &ran}, &requests})
	a.info.Files = fakePicker{files: []string{`C:\pics\design.png`, `C:\my docs\a very long report name.pdf`, `C:\notes\todo.txt`}}
	lines := strings.Split(plain(a.View()), "\n")
	row := a.output.Height + 1
	if top := lines[0]; strings.Index(top, "╭") != strings.Index(lines[row-1], "╭") || len([]rune(strings.TrimRight(top, " "))) != len([]rune(strings.TrimRight(lines[row-1], " "))) {
		t.Errorf("the input box must line up with the boxes above:\n%s\n%s", top, lines[row-1])
	}
	if clickAt(a, 5, row) != nil {
		t.Error("clicking the text must not open the picker")
	}
	cmd := clickAt(a, strings.Index(lines[row], "+"), row)
	if cmd == nil {
		t.Fatal("clicking the + must open the picker")
	}
	a.Update(cmd())

	view := plain(a.View())
	if strings.Count(view, "✕") != 3 {
		t.Errorf("want 3 chips with a cross:\n%s", view)
	}
	for _, want := range []string{"design.png", "a very long", "todo.txt"} {
		if !strings.Contains(view, want) {
			t.Errorf("missing chip %q:\n%s", want, view)
		}
	}
	if a.input.Value() != "" {
		t.Errorf("the picker must not write paths in the box, got %q", a.input.Value())
	}

	lines = strings.Split(view, "\n")
	chips := a.output.Height
	if !strings.Contains(lines[chips], "✕") || strings.Contains(lines[chips], "│") {
		t.Errorf("the chips must sit above the box, outside it: %q", lines[chips])
	}
	cross := strings.Index(lines[chips], "✕")
	clickAt(a, len([]rune(lines[chips][:cross])), chips)
	if len(a.files) != 2 || a.files[0] != `C:\my docs\a very long report name.pdf` {
		t.Fatalf("clicking the cross must remove that file, left %q", a.files)
	}

	a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("build this")})
	a.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if len(requests) != 1 || requests[0] != `build this @"C:\my docs\a very long report name.pdf" @"C:\notes\todo.txt"` {
		t.Errorf("the request must carry the files, got %q", requests)
	}
	if len(a.files) != 0 || !strings.Contains(plain(a.View()), "Files: a very long report name.pdf, todo.txt") {
		t.Errorf("sending must clear the chips and show the files under your message:\n%s", plain(a.View()))
	}
}

func TestManyFilesStayWithinThreeRows(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran})
	var files []string
	for i := range 40 {
		files = append(files, fmt.Sprintf(`C:\pics\photo%02d.png`, i))
	}
	a.Update(pickedMsg{files: files})
	view := plain(a.View())
	if a.chipRows() != maxChipRows || !strings.Contains(view, "more") || lipgloss.Height(view) != 40 {
		t.Errorf("40 files must fit in %d rows with a count of the rest, rows %d:\n%s", maxChipRows, a.chipRows(), view)
	}
	for _, line := range strings.Split(view, "\n") {
		if w := lipgloss.Width(line); w > 100 {
			t.Fatalf("a line is %d wide: %q", w, line)
		}
	}
}

func TestShortNameKeepsTheExtension(t *testing.T) {
	for path, want := range map[string]string{
		`C:\a\short.txt`:                    "short.txt",
		`C:\a\adasdasdasdasdasdasdas.txt`:   "adasdasdasd….txt",
		`C:\a\archive.backup-of-everything`: "archive.backup-…",
	} {
		if got := shortName(path, 16); got != want || len([]rune(got)) > 16 {
			t.Errorf("shortName(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestChipsLineUpWithTheBoxOnEveryRow(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran})
	for _, width := range []int{100, 87, 60, 30} {
		a.Update(tea.WindowSizeMsg{Width: width, Height: 40})
		a.Update(pickedMsg{files: []string{`C:\a\one.txt`, `C:\a\two.png`, `C:\a\three.pdf`, `C:\a\four.md`, `C:\a\five.go`, `C:\a\six.txt`}})
		lines := strings.Split(a.composer(), "\n")
		box := []rune(plain(lines[a.chipRows()]))
		left, right := slices.Index(box, '╭'), slices.Index(box, '╮')
		for row := range a.chipRows() {
			starts := len(lines[row]) - len(strings.TrimLeft(lines[row], " ")) - 1
			ends := lipgloss.Width(lines[row]) - 1
			full := row < a.chipRows()-1 || len(a.files)%a.perRow() == 0
			if starts != left || (full && ends != right) {
				t.Errorf("width %d row %d spans %d..%d, the box spans %d..%d", width, row, starts, ends, left, right)
			}
		}
		a.files = nil
	}
}

func TestShortPathBuildsWithoutAskingForOK(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran, short: true})
	submit(a, "rename the button")
	finish(a)

	want := []core.TaskType{core.TaskUnderstand, core.TaskBuild, core.TaskVerify}
	if !slices.Equal(ran, want) || a.job != nil {
		t.Errorf("ran %v, want %v with no OK and no close", ran, want)
	}
	view := plain(a.View())
	if !strings.Contains(view, "1 of 1 checks passed") || strings.Contains(view, "○ close") || strings.Contains(view, "✓ close") {
		t.Errorf("the verify step must count the checks and close must not show:\n%s", view)
	}
	if !strings.Contains(plain(a.log.render(100)), "build  Create the page, Add the styles") {
		t.Error("the build header must name every task")
	}
}

func TestCommitQuestionIsAskedOncePerProject(t *testing.T) {
	var ran []core.TaskType
	commits := ""
	a := testApp(fakeTasks{ran: &ran, short: true, commits: &commits})
	submit(a, "rename the button")
	finish(a)

	view := plain(a.View())
	if !a.askingCommits || len(ran) != 1 || !strings.Contains(view, "Commit after each finished task in shop?") || !strings.Contains(view, "waiting for your answer") {
		t.Fatalf("the first build must wait for the commit answer, ran %v:\n%s", ran, view)
	}
	a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	if !a.askingCommits || a.running {
		t.Fatal("only Y or N answer the question")
	}
	a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	finish(a)
	if commits != "yes" || len(ran) != 3 || !strings.Contains(plain(a.View()), "Zeus will commit each finished task in shop.") {
		t.Errorf("Y must save yes and build, commits %q ran %v", commits, ran)
	}

	submit(a, "rename the title")
	finish(a)
	if a.askingCommits || len(ran) != 6 {
		t.Errorf("the question must not come back in the same project, ran %v", ran)
	}
}

func TestEscCancelsTheCommitQuestion(t *testing.T) {
	var ran []core.TaskType
	commits := ""
	a := testApp(fakeTasks{ran: &ran, short: true, commits: &commits})
	submit(a, "rename the button")
	finish(a)
	a.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if a.askingCommits || a.job != nil || commits != "" || len(ran) != 1 {
		t.Errorf("Esc must cancel the request without answering, commits %q ran %v", commits, ran)
	}
}

func TestDraggingSelectsAndCopiesText(t *testing.T) {
	var ran []core.TaskType
	var copied string
	a := testApp(fakeTasks{ran: &ran})
	a.info.Clipboard = fakeClipboard{&copied}
	submit(a, "explain the project")
	finish(a)
	lines := strings.Split(plain(a.output.View()), "\n")
	row := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, "answer to explain the project") })
	if row < 0 {
		t.Fatal("the answer is not on screen")
	}
	end := strings.Index(lines[row], "(understand)") + len("(understand)") - 1

	a.Update(tea.MouseMsg{X: 0, Y: row, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	a.Update(tea.MouseMsg{X: end, Y: row, Action: tea.MouseActionMotion, Button: tea.MouseButtonLeft})
	if !strings.Contains(a.View(), selectedStyle.Render(strings.TrimRight(ansi.Cut(lines[row], 0, end+1), ""))) {
		t.Error("the dragged text must be highlighted")
	}
	a.Update(tea.MouseMsg{X: end, Y: row, Action: tea.MouseActionRelease})

	if copied != "answer to explain the project (understand)" || !strings.Contains(plain(a.View()), "Copied the selection") {
		t.Errorf("copied %q, want the answer without the bar", copied)
	}
	a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	if strings.Contains(plain(a.View()), "Copied the selection") {
		t.Error("the notice must go away with the next key")
	}
}

func TestCleanDropsTheScreenDecoration(t *testing.T) {
	for in, want := range map[string]string{
		" ▌ hello world   ":      "hello world",
		" ▌ │   indented code │": "  indented code",
		" ▌ ╭──────────╮":        "",
		"plain": "plain",
	} {
		if got := clean(in); got != want {
			t.Errorf("clean(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestQuestionBoxPicksAndTypesAnswers(t *testing.T) {
	var ran []core.TaskType
	var heard []string
	a := testApp(fakeTasks{ran: &ran, asks: true, heard: &heard})
	submit(a, "add an ODD section")
	finish(a)

	view := plain(a.View())
	for _, want := range []string{"Question 1 of 2", "Which ODD?", "> ● Outcome-Driven", "○ Observability-Driven", "Up/Down to choose"} {
		if !strings.Contains(view, want) {
			t.Fatalf("the question box is missing %q:\n%s", want, view)
		}
	}
	pressKeys(a, tea.KeyDown)
	if !strings.Contains(plain(a.View()), "> ● Observability-Driven") {
		t.Fatal("Down must move to the next option")
	}
	pressKeys(a, tea.KeyEnter)
	if !strings.Contains(plain(a.View()), "Where does it go?") || len(ran) != 1 {
		t.Fatalf("Enter must answer and show the next question, ran %v", ran)
	}
	pressKeys(a, tea.KeyEnter)
	if len(ran) != 1 {
		t.Fatal("a question with no options needs typed text")
	}
	submit(a, "after SDD")
	finish(a)

	want := "Which ODD?\nObservability-Driven\n\nWhere does it go?\nafter SDD"
	if len(ran) != 2 || ran[1] != core.TaskUnderstand || len(heard) != 1 || heard[0] != want {
		t.Errorf("ran %v heard %q, want understand again with both answers", ran, heard)
	}
	if !strings.Contains(plain(a.log.render(100)), "after SDD") {
		t.Error("the answers must show in the conversation")
	}
}

func TestApprovalBoxCanCancelTheSpec(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran, plan: true})
	submit(a, "make a page")
	finish(a)
	view := plain(a.View())
	for _, want := range []string{"Build this spec?", "> ● Yes, build it", "○ No, cancel it", "type what to change in the spec"} {
		if !strings.Contains(view, want) {
			t.Fatalf("the approval box is missing %q:\n%s", want, view)
		}
	}
	pressKeys(a, tea.KeyDown, tea.KeyEnter)
	if len(ran) != 1 || a.job != nil || !strings.Contains(plain(a.View()), "Request cancelled.") {
		t.Errorf("No must cancel the spec, ran %v", ran)
	}
}

func TestCommitBoxAnswersWithEnter(t *testing.T) {
	var ran []core.TaskType
	commits := ""
	a := testApp(fakeTasks{ran: &ran, short: true, commits: &commits})
	submit(a, "rename the button")
	finish(a)
	if !strings.Contains(plain(a.View()), "> ● Yes, commit each finished task") {
		t.Fatal("the commit question must show as a box")
	}
	pressKeys(a, tea.KeyDown, tea.KeyEnter)
	finish(a)
	if commits != "no" || len(ran) != 3 {
		t.Errorf("Down and Enter must answer no and build, commits %q ran %v", commits, ran)
	}
}

func TestUndoAsksFirst(t *testing.T) {
	var ran []core.TaskType
	undone := 0
	a := testApp(fakeTasks{ran: &ran, undone: &undone})

	submit(a, "/undo")
	if view := plain(a.View()); undone != 0 || !strings.Contains(view, "Files that go back: index.html, main.go") || !strings.Contains(view, "> ● Yes, undo it") {
		t.Fatalf("undone %d, want a box with the files first:\n%s", undone, view)
	}
	pressKeys(a, tea.KeyEsc)
	if undone != 0 || a.undoing != nil || !strings.Contains(plain(a.View()), "Nothing was undone.") {
		t.Error("Esc must keep the changes")
	}
	submit(a, "/undo")
	pressKeys(a, tea.KeyDown, tea.KeyEnter)
	if undone != 0 {
		t.Error("No must keep the changes")
	}
	submit(a, "/undo")
	pressKeys(a, tea.KeyEnter)
	if undone != 1 || !strings.Contains(plain(a.View()), "Undone. The project is as it was before the last request.") {
		t.Errorf("undone %d, want 1", undone)
	}
}

func TestUndoExplainsWhenItCannot(t *testing.T) {
	var ran []core.TaskType
	a := testApp(fakeTasks{ran: &ran})
	submit(a, "/undo")
	if a.undoing != nil || !strings.Contains(plain(a.View()), "there is nothing to undo") {
		t.Errorf("want the reason:\n%s", plain(a.View()))
	}
}
