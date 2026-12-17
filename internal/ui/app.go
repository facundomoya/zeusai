package ui

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"zeusai/internal/core"
	"zeusai/internal/engine"
	"zeusai/internal/router"
)

type Tasks interface {
	Choice(task core.TaskType) (router.Option, bool)
	Run(ctx context.Context, job *engine.Job, task core.TaskType, out io.Writer) (core.Usage, error)
	Usage(ctx context.Context) (engine.Report, error)
	Remember(ctx context.Context, note string) error
	Memories(ctx context.Context) ([]core.Memory, error)
	Forget(ctx context.Context) error
}

type AppInfo struct {
	Version   string
	Folder    string
	Providers []ProviderRow
	Tasks     Tasks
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

type app struct {
	ctx    context.Context
	info   AppInfo
	input  textinput.Model
	output viewport.Model
	log    strings.Builder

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
	cancel        context.CancelFunc
	msgs          chan tea.Msg
}

func newApp(ctx context.Context, info AppInfo) *app {
	input := textinput.New()
	input.Prompt = "> "
	input.Placeholder = "type a task and press Enter"
	input.Focus()
	a := &app{ctx: ctx, info: info, input: input, output: viewport.New(0, 0)}
	if info.Tasks == nil {
		a.log.WriteString(noProviderGuide(info.Providers))
	} else {
		a.log.WriteString(welcome(info.Folder))
	}
	return a
}

func (a *app) Init() tea.Cmd { return tea.Batch(textinput.Blink, tea.SetWindowTitle("Zeus")) }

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
				a.log.WriteString(muted.Render("Plan cancelled.") + "\n")
				a.refresh()
			default:
				return a, tea.Quit
			}
			return a, nil
		case tea.KeyEnter:
			return a, a.submit()
		case tea.KeyUp:
			a.output.ScrollUp(1)
			return a, nil
		case tea.KeyDown:
			a.output.ScrollDown(1)
			return a, nil
		case tea.KeyPgUp, tea.KeyPgDown:
			var cmd tea.Cmd
			a.output, cmd = a.output.Update(msg)
			return a, cmd
		}
	case tea.MouseMsg:
		var cmd tea.Cmd
		a.output, cmd = a.output.Update(msg)
		return a, cmd
	case chunkMsg:
		a.log.WriteString(string(msg))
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
			a.log.WriteString("\n" + Error(msg.err.Error()))
		}
		a.log.WriteString("\n" + muted.Render(usageLine(time.Since(a.started), msg.usage)) + "\n")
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
	return a, cmd
}

func (a *app) submit() tea.Cmd {
	prompt := strings.TrimSpace(a.input.Value())
	if a.running || a.info.Tasks == nil || (prompt == "" && !a.approving) {
		return nil
	}
	a.input.SetValue("")
	a.output.GotoBottom()
	defer a.refresh()
	if prompt == "" {
		a.approving = false
		return a.step(engine.BuildSteps[0])
	}
	a.log.WriteString("\n> " + prompt + "\n")

	forgetAsked := a.forgetAsked
	a.forgetAsked = false
	if strings.HasPrefix(prompt, "/") {
		a.log.WriteString(a.command(prompt, forgetAsked))
		return nil
	}
	if a.approving {
		a.approving = false
		a.job.Feedback = prompt
	} else {
		a.job, a.results, a.taskNames = engine.NewJob(prompt), map[core.TaskType]stepResult{}, nil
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
		a.log.WriteString("\n" + accent.Render("Press Enter to build this plan, type what to change in it, or press Esc to cancel.") + "\n")
	default:
		if i := slices.Index(engine.BuildSteps, a.task); i+1 < len(engine.BuildSteps) {
			return a.step(engine.BuildSteps[i+1])
		}
		a.finish()
	}
	return nil
}

func (a *app) finish() {
	a.log.WriteString("\n" + a.progress())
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
	case name == "/forget":
		a.forgetAsked = true
		return accent.Render("This deletes everything Zeus remembers about "+filepath.Base(a.info.Folder)+". Type /forget again to confirm.") + "\n"
	}
	return Error("Unknown command. Use /usage, /memory, /remember <note> or /forget, or press Esc to go back to init and config.") + "\n"
}

func (a *app) step(task core.TaskType) tea.Cmd {
	choice, ok := a.info.Tasks.Choice(task)
	if !ok {
		a.log.WriteString(Error("No AI that is on can do the "+stepName(task)+" step. Choose one in config.") + "\n")
		a.job = nil
		return nil
	}
	a.task = task
	a.running, a.activity, a.frame, a.started = true, "Thinking", 0, time.Now()
	header := strings.TrimSpace(AnswerHeader(choice.Provider.Name(), choice.Model.Name, task))
	if task == core.TaskImplement {
		header += fmt.Sprintf("  task %d of %d: %s", a.job.Done+1, len(a.job.Tasks), a.job.Tasks[a.job.Done])
	}
	fmt.Fprintf(&a.log, "\n%s\n\n", accent.Render(header))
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
	inner := a.width - 4
	a.input.Width = inner - 2
	a.output.Width = a.width - 2
	used := lipgloss.Height(a.header()) + 3 + 1
	if p := a.providers(); p != "" {
		used += lipgloss.Height(p)
	}
	a.output.Height = max(a.height-used, 1)
	a.refresh()
}

func (a *app) refresh() {
	atBottom := a.output.AtBottom()
	content := pretty(a.log.String(), a.output.Width-4)
	if a.job != nil {
		content = strings.TrimRight(content, "\n") + "\n\n" + a.progress()
	}
	a.output.SetContent(lipgloss.NewStyle().Width(a.output.Width).Padding(0, 1).Render(content))
	if atBottom {
		a.output.GotoBottom()
	}
}

func (a *app) header() string {
	info := muted.Render("AI task router  ") + a.info.Version
	project := muted.Render("project ") + accent.Render(filepath.Base(a.info.Folder)) + muted.Render("  "+a.info.Folder)
	content := lipgloss.JoinVertical(lipgloss.Center, accent.Render(strings.Trim(Logo, "\n")), "", info, project)
	return box.Width(a.width - 2).Align(lipgloss.Center).Render(content)
}

func (a *app) providers() string {
	var lines []string
	for _, p := range a.info.Providers {
		if p.State.Status == core.StatusReady || p.State.Status == core.StatusLimitReached {
			lines = append(lines, ProviderLine(p.Name, p.State))
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return box.Width(a.width - 2).Render(strings.Join(lines, "\n"))
}

func (a *app) View() string {
	if a.width == 0 {
		return ""
	}
	parts := []string{a.header()}
	if p := a.providers(); p != "" {
		parts = append(parts, p)
	}
	parts = append(parts,
		a.output.View(),
		box.Width(a.width-2).Render(a.input.View()),
		keyHelp("Enter", "run", "Esc", "stop or back", "Up/Down PgUp/PgDn", "scroll", "Ctrl+C", "quit"))
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

func welcome(folder string) string {
	var b strings.Builder
	b.WriteString("Type what you want done in " + filepath.Base(folder) + " and press Enter.\n")
	b.WriteString(muted.Render("Commands: ") + "/usage" + muted.Render(" what you used · ") + "/memory" + muted.Render(" what Zeus remembers") + "\n")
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
