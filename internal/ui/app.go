package ui

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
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
	Plan(prompt string) engine.Plan
	Run(ctx context.Context, plan engine.Plan, choice router.Option, out io.Writer) (core.Usage, error)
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
	chunkMsg string
	doneMsg  struct {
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

type app struct {
	ctx    context.Context
	info   AppInfo
	input  textinput.Model
	output viewport.Model
	log    strings.Builder

	width, height int
	plan          engine.Plan
	choices       []router.Option
	cursor        int
	pickNext      bool
	forgetAsked   bool
	running       bool
	started       time.Time
	quit          bool
	gotOutput     bool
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
			if !a.running && len(a.choices) == 0 {
				return a, tea.Quit
			}
			if a.running {
				a.cancel()
			}
			a.choices = nil
			a.refresh()
			return a, nil
		case tea.KeyEnter:
			if len(a.choices) > 0 {
				return a, a.run(a.choices[a.cursor])
			}
			return a, a.submit()
		case tea.KeyUp, tea.KeyDown:
			if len(a.choices) > 0 {
				a.move(msg.Type)
			} else if msg.Type == tea.KeyUp {
				a.output.ScrollUp(1)
			} else {
				a.output.ScrollDown(1)
			}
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
		a.gotOutput = true
		a.log.WriteString(string(msg))
		a.refresh()
		return a, wait(a.msgs)
	case doneMsg:
		a.running = false
		a.cancel()
		if msg.err != nil {
			a.log.WriteString("\n" + Error(msg.err.Error()))
		}
		a.log.WriteString("\n" + muted.Render(usageLine(time.Since(a.started), msg.usage)) + "\n")
		a.refresh()
		return a, nil
	case tickMsg:
		if !a.running || a.gotOutput {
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
	if prompt == "" || a.running || a.info.Tasks == nil {
		return nil
	}
	a.input.SetValue("")
	a.output.GotoBottom()
	a.log.WriteString("\n" + accent.Render("> "+prompt) + "\n")
	defer a.refresh()

	forgetAsked := a.forgetAsked
	a.forgetAsked = false
	if strings.HasPrefix(prompt, "/") {
		a.log.WriteString(a.command(prompt, forgetAsked))
		return nil
	}
	a.plan = a.info.Tasks.Plan(prompt)
	if len(a.plan.Options) == 0 {
		a.log.WriteString(Error("No AI that is on can run this task.") + "\n")
		return nil
	}
	if a.pickNext {
		a.pickNext = false
		a.choices, a.cursor = a.plan.Options, 0
		return nil
	}
	return a.run(a.plan.Options[0])
}

func (a *app) command(prompt string, forgetAsked bool) string {
	name, arg, _ := strings.Cut(prompt, " ")
	arg = strings.TrimSpace(arg)
	switch {
	case name == "/model":
		a.pickNext = true
		return muted.Render("Type the task; then you choose which AI does it.") + "\n"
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
	return Error("Unknown command. Use /model, /usage, /memory, /remember <note> or /forget, or press Esc to go back to init and config.") + "\n"
}

func (a *app) move(key tea.KeyType) {
	if key == tea.KeyUp {
		a.cursor = max(a.cursor-1, 0)
	} else {
		a.cursor = min(a.cursor+1, len(a.choices)-1)
	}
	a.refresh()
}

func (a *app) run(choice router.Option) tea.Cmd {
	a.choices = nil
	a.running, a.gotOutput, a.frame, a.started = true, false, 0, time.Now()
	fmt.Fprintf(&a.log, "\n%s\n\n", accent.Render(strings.TrimSpace(AnswerHeader(choice.Provider.Name(), choice.Model.Name, a.plan.TaskType))))
	a.refresh()

	ctx, cancel := context.WithCancel(a.ctx)
	a.cancel = cancel
	a.msgs = make(chan tea.Msg)
	go func(plan engine.Plan, out chan<- tea.Msg) {
		usage, err := a.info.Tasks.Run(ctx, plan, choice, msgWriter(out))
		out <- doneMsg{usage, err}
	}(a.plan, a.msgs)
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
	content := a.log.String()
	if a.running && !a.gotOutput {
		content += accent.Render("ZEUS " + loadingBar(a.frame))
	}
	if len(a.choices) > 0 {
		content += a.picker()
	}
	a.output.SetContent(lipgloss.NewStyle().Width(a.output.Width).Padding(0, 1).Render(content))
	if atBottom {
		a.output.GotoBottom()
	}
}

func (a *app) picker() string {
	var b strings.Builder
	fmt.Fprintf(&b, "\n%s %s%s\n\n", muted.Render("Task type:"), words(string(a.plan.TaskType)), muted.Render(". Choose the AI:"))
	for i, c := range a.choices {
		b.WriteString(cursorLine(i == a.cursor, fmt.Sprintf("%-16s %s", c.Provider.Name(), c.Model.Name)) + "\n")
	}
	b.WriteString("\n" + keyHelp("Up/Down", "choose", "Enter", "run", "Esc", "cancel") + "\n")
	return b.String()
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
		keyHelp("Enter", "run", "Esc", "stop or back", "Up/Down", "scroll", "/model", "choose the AI for the next task", "/usage", "what you used", "/memory", "what Zeus remembers", "Ctrl+C", "quit"))
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

func welcome(folder string) string {
	var b strings.Builder
	b.WriteString("Type what you want done in " + accent.Render(filepath.Base(folder)) + " and press Enter. For example:\n\n")
	for _, example := range []string{"explain this project", "fix the error in the login", "add tests for the parser"} {
		b.WriteString("  " + accent.Render(example) + "\n")
	}
	b.WriteString("\n" + muted.Render("Each kind of task goes to the AI chosen for it in config. Zeus remembers what was done here and tells the next AI.") + "\n")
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
