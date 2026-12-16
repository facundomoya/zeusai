package ui

import (
	"context"
	"fmt"
	"io"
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

// Tasks plans and runs tasks; the engine does it.
type Tasks interface {
	Plan(prompt string) engine.Plan
	Run(ctx context.Context, plan engine.Plan, choice router.Option, out io.Writer) (core.Usage, error)
}

// AppInfo is what the main screen shows.
type AppInfo struct {
	Version   string
	Folder    string // where tasks run
	Providers []ProviderRow
	Tasks     Tasks // nil when no AI is ready
}

// ProviderRow is one provider in the providers panel.
type ProviderRow struct {
	Name, Website string
	State         core.ProviderState
}

// RunApp shows Zeus's full-screen main screen until the user leaves it.
// quit is true when the user quit Zeus, and false when they went back to the start screen.
func RunApp(ctx context.Context, info AppInfo) (quit bool, err error) {
	final, err := tea.NewProgram(newApp(ctx, info), tea.WithAltScreen(), tea.WithMouseCellMotion()).Run()
	if err != nil {
		return true, fmt.Errorf("main screen: %w", err)
	}
	return final.(*app).quit, nil
}

// Messages the running task sends to the screen.
type (
	chunkMsg string
	doneMsg  struct {
		usage core.Usage
		err   error
	}
	tickMsg struct{}
)

// msgWriter turns the AI's output into messages for the screen.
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
	log    strings.Builder // everything shown in the answers area

	width, height int
	plan          engine.Plan     // the task being chosen or run
	choices       []router.Option // what the user picks from; empty when not picking
	cursor        int
	pickNext      bool // after /model: the user chooses the AI for the next task
	running       bool
	started       time.Time // when the running task started
	quit          bool      // Ctrl+C quits Zeus; Esc only leaves this screen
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
				return a, tea.Quit // back to the start screen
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
		a.output, cmd = a.output.Update(msg) // the wheel scrolls the answers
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

// submit runs the typed task with the AI chosen in config for its kind,
// or lets the user choose the AI after /model.
func (a *app) submit() tea.Cmd {
	prompt := strings.TrimSpace(a.input.Value())
	if prompt == "" || a.running || a.info.Tasks == nil {
		return nil
	}
	a.input.SetValue("")
	a.output.GotoBottom() // a new task shows its answer as it arrives
	a.log.WriteString("\n" + accent.Render("> "+prompt) + "\n")
	defer a.refresh()

	if prompt == "/model" {
		a.pickNext = true
		a.log.WriteString(muted.Render("Type the task; then you choose which AI does it.") + "\n")
		return nil
	}
	if strings.HasPrefix(prompt, "/") {
		a.log.WriteString(Error("Unknown command. Use /model, or press Esc to go back to init and config.") + "\n")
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

func (a *app) move(key tea.KeyType) {
	if key == tea.KeyUp {
		a.cursor = max(a.cursor-1, 0)
	} else {
		a.cursor = min(a.cursor+1, len(a.choices)-1)
	}
	a.refresh()
}

// run runs the chosen option in the background; its output arrives as messages.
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

// layout gives the answers area whatever height the other parts leave.
func (a *app) layout() {
	inner := a.width - 4 // border and padding
	a.input.Width = inner - 2
	a.output.Width = a.width - 2
	used := lipgloss.Height(a.header()) + 3 + 1 // input box and footer
	if p := a.providers(); p != "" {
		used += lipgloss.Height(p)
	}
	a.output.Height = max(a.height-used, 1)
	a.refresh()
}

// refresh redraws the answers area. It follows new output only while the user
// is at the end, so scrolling up to read stays where it is.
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

// picker lists the options for the task; the cursor marks the one Enter runs.
func (a *app) picker() string {
	var b strings.Builder
	fmt.Fprintf(&b, "\n%s %s%s\n\n", muted.Render("Task type:"), words(string(a.plan.TaskType)), muted.Render(". Choose the AI:"))
	for i, c := range a.choices {
		b.WriteString(cursorLine(i == a.cursor, fmt.Sprintf("%-16s %s", c.Provider.Name(), c.Model.Name)) + "\n")
	}
	b.WriteString("\n" + keyHelp("Up/Down", "choose", "Enter", "run", "Esc", "cancel") + "\n")
	return b.String()
}

// header shows the logo with the version under it, centered.
func (a *app) header() string {
	info := muted.Render("AI task router  ") + a.info.Version
	content := lipgloss.JoinVertical(lipgloss.Center, accent.Render(strings.Trim(Logo, "\n")), "", info)
	return box.Width(a.width - 2).Align(lipgloss.Center).Render(content)
}

// providers lists the AIs Zeus can use right now.
func (a *app) providers() string {
	var lines []string
	for _, p := range a.info.Providers {
		if p.State.Status == core.StatusReady {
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
		keyHelp("Enter", "run", "Esc", "stop or back", "Up/Down", "scroll", "/model", "choose the AI for the next task", "Ctrl+C", "quit"))
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

// welcome tells the user what to do on the main screen.
func welcome(folder string) string {
	var b strings.Builder
	b.WriteString(muted.Render("Working in ") + folder + "\n\n")
	b.WriteString("Type what you want done in this folder and press Enter. For example:\n\n")
	for _, example := range []string{"explain this project", "fix the error in the login", "add tests for the parser"} {
		b.WriteString("  " + accent.Render(example) + "\n")
	}
	b.WriteString("\n" + muted.Render("Each kind of task goes to the AI chosen for it in config.") + "\n")
	return b.String()
}

// noProviderGuide tells the user how to get an AI ready, without commands to type.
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
