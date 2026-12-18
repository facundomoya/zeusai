package ui

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"zeusai/internal/core"
	"zeusai/internal/engine"
	"zeusai/internal/ports"
	"zeusai/internal/router"
)

type Tasks interface {
	Choice(task core.TaskType) (router.Option, bool)
	Run(ctx context.Context, job *engine.Job, task core.TaskType, out io.Writer) (core.Usage, error)
	Usage(ctx context.Context) (engine.Report, error)
	Remember(ctx context.Context, note string) error
	Memories(ctx context.Context) ([]core.Memory, error)
	Forget(ctx context.Context) error
	Move(dir string) (string, error)
	Job(request string) (*engine.Job, error)
}

type AppInfo struct {
	Version   string
	Folder    string
	Providers []ProviderRow
	Tasks     Tasks
	Clipboard ports.Clipboard
	Files     ports.FilePicker
}

type ProviderRow struct {
	ID, Name, Website string
	State             core.ProviderState
}

func RunApp(ctx context.Context, info AppInfo) (quit bool, err error) {
	final, err := tea.NewProgram(newApp(ctx, info), tea.WithAltScreen(), tea.WithMouseCellMotion()).Run()
	if err != nil {
		return true, fmt.Errorf("main screen: %w", err)
	}
	return final.(*app).quit, nil
}

type (
	chunkMsg    string
	activityMsg string
	doneMsg     struct {
		usage core.Usage
		err   error
	}
	tickMsg struct{}
)

type msgWriter chan<- tea.Msg

func (w msgWriter) Write(p []byte) (int, error) {
	w <- chunkMsg(p)
	return len(p), nil
}

func (w msgWriter) Activity(text string) { w <- activityMsg(text) }

const maxInputLines = 4

type app struct {
	ctx    context.Context
	info   AppInfo
	input  textarea.Model
	output viewport.Model
	log    history

	width, height int
	job           *engine.Job
	task          core.TaskType
	approving     bool
	forgetAsked   bool
	running       bool
	started       time.Time
	quit          bool
	activity      string
	results       map[core.TaskType]stepResult
	taskNames     []string
	tasksDone     int
	frame         int
	dragging      bool
	grab          int
	files         []string
	sent          []string
	recall        int
	cancel        context.CancelFunc
	msgs          chan tea.Msg
}

func newApp(ctx context.Context, info AppInfo) *app {
	input := textarea.New()
	input.SetPromptFunc(2, func(line int) string {
		if line == 0 {
			return "> "
		}
		return "  "
	})
	input.Placeholder = "type a task and press Enter"
	input.ShowLineNumbers = false
	input.CharLimit = 0
	input.KeyMap.InsertNewline.SetEnabled(false)
	input.FocusedStyle.CursorLine = lipgloss.NewStyle()
	input.FocusedStyle.Placeholder = muted
	input.SetHeight(1)
	input.Focus()
	a := &app{ctx: ctx, info: info, input: input, output: viewport.New(0, 0)}
	if info.Tasks == nil {
		a.log.note(noProviderGuide(info.Providers))
	} else {
		a.log.note(welcome(info.Folder))
	}
	return a
}

func (a *app) Init() tea.Cmd { return tea.Batch(textarea.Blink, tea.SetWindowTitle("Zeus")) }

func (a *app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width, a.height = msg.Width, msg.Height
		a.layout()
	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyCtrlC:
			if a.cancel != nil {
				a.cancel()
			}
			a.quit = true
			return a, tea.Quit
		case tea.KeyEsc:
			switch {
			case a.running:
				a.cancel()
			case a.approving:
				a.approving, a.job = false, nil
				a.log.note(muted.Render("Plan cancelled."))
				a.refresh()
			default:
				return a, tea.Quit
			}
			return a, nil
		case tea.KeyEnter:
			return a, a.submit()
		case tea.KeyUp:
			a.recallSent(-1)
			return a, nil
		case tea.KeyDown:
			a.recallSent(1)
			return a, nil
		case tea.KeyPgUp, tea.KeyPgDown:
			var cmd tea.Cmd
			a.output, cmd = a.output.Update(msg)
			return a, cmd
		}
	case tea.MouseMsg:
		if !a.dragging && msg.Y >= a.output.Height {
			return a, a.onComposer(msg)
		}
		if a.onScrollbar(msg) {
			return a, nil
		}
		var cmd tea.Cmd
		a.output, cmd = a.output.Update(msg)
		return a, cmd
	case pickedMsg:
		a.attach(msg)
		return a, nil
	case chunkMsg:
		a.log.write(string(msg))
		a.refresh()
		return a, wait(a.msgs)
	case activityMsg:
		a.activity = string(msg)
		a.refresh()
		return a, wait(a.msgs)
	case doneMsg:
		a.running = false
		a.cancel()
		if msg.err != nil {
			a.log.note(Error(msg.err.Error()))
		}
		a.log.note(muted.Render(usageLine(time.Since(a.started), msg.usage)))
		cmd := a.next(msg.err)
		a.refresh()
		return a, cmd
	case tickMsg:
		if !a.running {
			return a, nil
		}
		a.frame++
		a.refresh()
		return a, tick()
	}
	var cmd tea.Cmd
	a.input, cmd = a.input.Update(msg)
	a.fitInput()
	return a, cmd
}

func (a *app) fitInput() {
	if lines := min(max(a.input.LineInfo().Height, 1), maxInputLines); lines != a.input.Height() {
		a.input.SetHeight(lines)
		a.layout()
	}
}

func (a *app) recallSent(step int) {
	i := a.recall + step
	if i < 0 || i > len(a.sent) {
		return
	}
	a.recall = i
	a.input.Reset()
	if i < len(a.sent) {
		a.input.InsertString(a.sent[i])
	}
	a.fitInput()
}

func (a *app) submit() tea.Cmd {
	prompt := strings.TrimSpace(a.input.Value())
	if a.running || a.info.Tasks == nil || (prompt == "" && !a.approving) {
		return nil
	}
	a.input.Reset()
	a.input.SetHeight(1)
	if prompt != "" && (len(a.sent) == 0 || a.sent[len(a.sent)-1] != prompt) {
		a.sent = append(a.sent, prompt)
	}
	a.recall = len(a.sent)
	a.output.GotoBottom()
	defer a.refresh()
	if prompt == "" {
		a.approving = false
		return a.step(engine.BuildSteps[0])
	}
	request, shown := prompt, prompt
	if !a.approving && !strings.HasPrefix(prompt, "/") {
		request, shown = a.takeFiles(prompt)
	}
	a.log.add(yours, "", shown)

	forgetAsked := a.forgetAsked
	a.forgetAsked = false
	if strings.HasPrefix(prompt, "/") {
		if reply := a.command(prompt, forgetAsked); reply != "" {
			a.log.note(strings.TrimRight(reply, "\n"))
		}
		if prompt == "/clear" {
			return tea.ClearScreen
		}
		return nil
	}
	if a.approving {
		a.approving = false
		a.job.Feedback = prompt
	} else {
		job, err := a.info.Tasks.Job(request)
		if err != nil {
			a.log.note(Error(err.Error()))
			return nil
		}
		a.job, a.results, a.taskNames = job, map[core.TaskType]stepResult{}, nil
	}
	return a.step(core.TaskArchitecture)
}

func (a *app) next(err error) tea.Cmd {
	a.taskNames, a.tasksDone = a.job.Tasks, a.job.Done
	r := a.results[a.task]
	r.took += time.Since(a.started)
	r.failed = err != nil
	r.done = err != nil || a.task != core.TaskImplement || !a.job.TasksLeft()
	a.results[a.task] = r
	switch {
	case a.task == core.TaskArchitecture && a.job.Answered && err == nil:
		a.job = nil
	case err != nil:
		a.finish()
	case !r.done:
		return a.step(a.task)
	case a.task == core.TaskArchitecture:
		a.approving = true
		a.log.note(accent.Render("Press Enter to build this plan, type what to change in it, or press Esc to cancel."))
	default:
		if i := slices.Index(engine.BuildSteps, a.task); i+1 < len(engine.BuildSteps) {
			return a.step(engine.BuildSteps[i+1])
		}
		a.finish()
	}
	return nil
}

func (a *app) finish() {
	a.log.note(strings.TrimRight(a.progress(), "\n"))
	a.job = nil
}

func (a *app) command(prompt string, forgetAsked bool) string {
	name, arg, _ := strings.Cut(prompt, " ")
	arg = strings.TrimSpace(arg)
	switch {
	case name == "/usage":
		r, err := a.info.Tasks.Usage(a.ctx)
		if err != nil {
			return Error(err.Error()) + "\n"
		}
		return usageReport(r, a.info.Providers, time.Now())
	case name == "/remember" && arg != "":
		if err := a.info.Tasks.Remember(a.ctx, arg); err != nil {
			return Error(err.Error()) + "\n"
		}
		return green.Render("Remembered. Every AI will get this note with its tasks in this project.") + "\n"
	case name == "/memory":
		list, err := a.info.Tasks.Memories(a.ctx)
		if err != nil {
			return Error(err.Error()) + "\n"
		}
		return memoryList(filepath.Base(a.info.Folder), list)
	case name == "/forget" && forgetAsked:
		if err := a.info.Tasks.Forget(a.ctx); err != nil {
			return Error(err.Error()) + "\n"
		}
		return green.Render("Zeus forgot everything about "+filepath.Base(a.info.Folder)+".") + "\n"
	case name == "/copy":
		text := a.log.lastAnswer()
		if text == "" || a.info.Clipboard == nil {
			return Error("There is no answer to copy yet.") + "\n"
		}
		if err := a.info.Clipboard.Copy(text); err != nil {
			return Error(err.Error()) + "\n"
		}
		return green.Render("Copied the last answer. Paste it anywhere with Ctrl+V.") + "\n"
	case name == "/clear":
		a.log, a.approving, a.job = nil, false, nil
		a.log.note(welcome(a.info.Folder))
		return ""
	case name == "/move" && a.job != nil:
		return Error("Build or cancel the plan first, then move.") + "\n"
	case name == "/move" && arg != "":
		dir, err := a.info.Tasks.Move(strings.Trim(arg, `"'`))
		if err != nil {
			return Error(err.Error()) + "\n"
		}
		a.info.Folder = dir
		return green.Render("Now working in "+filepath.Base(dir)+"  "+dir) + "\n"
	case name == "/forget":
		a.forgetAsked = true
		return accent.Render("This deletes everything Zeus remembers about "+filepath.Base(a.info.Folder)+". Type /forget again to confirm.") + "\n"
	}
	return Error("Unknown command. Press Esc and open help to see the commands.") + "\n"
}

func (a *app) step(task core.TaskType) tea.Cmd {
	choice, ok := a.info.Tasks.Choice(task)
	if !ok {
		a.log.note(Error("No AI that is on can do the " + stepName(task) + " step. Choose one in config."))
		a.job = nil
		return nil
	}
	a.task = task
	a.running, a.activity, a.frame, a.started = true, "Thinking", 0, time.Now()
	header := strings.TrimSpace(AnswerHeader(choice.Provider.Name(), choice.Model.Name, task))
	if task == core.TaskImplement {
		header += fmt.Sprintf("  task %d of %d: %s", a.job.Done+1, len(a.job.Tasks), a.job.Tasks[a.job.Done])
	}
	a.log.add(answer, header, "")
	a.refresh()

	ctx, cancel := context.WithCancel(a.ctx)
	a.cancel = cancel
	a.msgs = make(chan tea.Msg)
	go func(job *engine.Job, out chan<- tea.Msg) {
		usage, err := a.info.Tasks.Run(ctx, job, task, msgWriter(out))
		out <- doneMsg{usage, err}
	}(a.job, a.msgs)
	return tea.Batch(wait(a.msgs), tick())
}

func wait(msgs <-chan tea.Msg) tea.Cmd {
	return func() tea.Msg { return <-msgs }
}

func tick() tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg { return tickMsg{} })
}

func (a *app) layout() {
	a.input.SetWidth(a.width - 13)
	a.output.Width = a.width - 3
	a.output.Height = max(a.height-a.input.Height()-a.chipRows()-2-lipgloss.Height(a.keys()), 1)
	a.refresh()
}

func (a *app) refresh() {
	atBottom := a.output.AtBottom()
	width := a.output.Width - 2
	content := a.intro(width) + "\n" + a.log.render(width)
	if a.job != nil {
		content = strings.TrimRight(content, "\n") + "\n\n" + a.progress()
	}
	a.output.SetContent(lipgloss.NewStyle().Width(a.output.Width).Padding(0, 1).Render(content))
	if atBottom {
		a.output.GotoBottom()
	}
}

func (a *app) intro(width int) string {
	info := muted.Render("AI task router  ") + a.info.Version
	project := muted.Render("project ") + accent.Render(filepath.Base(a.info.Folder)) + muted.Render("  "+a.info.Folder)
	header := lipgloss.JoinVertical(lipgloss.Center, accent.Render(strings.Trim(Logo, "\n")), "", info, project)
	parts := []string{box.Width(width - 2).Align(lipgloss.Center).Render(header)}
	var lines []string
	for _, p := range a.info.Providers {
		if p.State.Status == core.StatusReady || p.State.Status == core.StatusLimitReached {
			lines = append(lines, ProviderLine(p.Name, p.State))
		}
	}
	if len(lines) > 0 {
		parts = append(parts, box.Width(width-2).Render(strings.Join(lines, "\n")))
	}
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

func (a *app) View() string {
	if a.width == 0 {
		return ""
	}
	return lipgloss.JoinVertical(lipgloss.Left,
		lipgloss.JoinHorizontal(lipgloss.Top, a.output.View(), a.scrollbar()),
		a.composer(),
		a.keys())
}

func (a *app) keys() string {
	return lipgloss.NewStyle().Width(a.width).PaddingLeft(1).Render(keyHelp("Enter", "run", "Esc", "stop or back", "Up/Down", "earlier messages", "PgUp/PgDn", "scroll", "Ctrl+C", "quit"))
}

func welcome(folder string) string {
	var b strings.Builder
	b.WriteString("Type what you want done in " + filepath.Base(folder) + " and press Enter.\n")
	b.WriteString(muted.Render("Each request goes step by step: one AI plans it, you approve the plan, and the AIs chosen in config build it, test it and explain it.") + "\n")
	return b.String()
}

func noProviderGuide(rows []ProviderRow) string {
	var b strings.Builder
	b.WriteString(red.Render("No AI is ready to run tasks yet.") + "\n\n")
	b.WriteString("Zeus works with the AI tools you already have. Get one of these and sign in:\n\n")
	for _, r := range rows {
		if r.State.Status != core.StatusDisabled {
			fmt.Fprintf(&b, "  %-16s %s\n", r.Name, r.Website)
		}
	}
	b.WriteString("\nThen open Zeus again and choose config to turn it on.\n")
	return b.String()
}
