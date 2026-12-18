package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"zeusai/internal/core"
	"zeusai/internal/ports"
)

type SetupRow struct {
	ID, Name, Website string
	State             core.ProviderState
	Enabled           bool
	Access            core.Access
}

type TaskRow struct {
	Type    core.TaskType
	Choices []TaskChoice
	Current int
}

type TaskChoice struct {
	ProviderID, ModelID, Model string
}

var (
	accessOrder = []core.Access{core.AccessSubscription, core.AccessFree, core.AccessPayPerUse, core.AccessUnknown}

	taskHelp = map[core.TaskType]string{
		core.TaskArchitecture: "the first step of every request: answers your questions, or plans the change before any code is written",
		core.TaskImplement:    "writes the code, following the plan you approved",
		core.TaskTests:        "adds and runs tests for what was built, and fixes what fails",
		core.TaskExplain:      "tells you briefly what was done and how to try it",
	}
)

type question int

const (
	noQuestion question = iota
	askSave
	askLeave
)

type SetupResult struct {
	Ready       []SetupRow
	Tasks       []TaskRow
	Sound       bool
	Saved       bool
	SearchAgain bool
}

func RunSetup(rows []SetupRow, tasks []TaskRow, soundOn bool, sound ports.SoundPlayer) (SetupResult, error) {
	m := newSetup(rows, tasks)
	m.soundOn, m.sound = soundOn, sound
	final, err := tea.NewProgram(m, tea.WithAltScreen()).Run()
	if err != nil {
		return SetupResult{}, fmt.Errorf("setup screen: %w", err)
	}
	m = final.(setupModel)
	return SetupResult{Ready: m.ready, Tasks: m.tasks, Sound: m.soundOn, Saved: m.saved, SearchAgain: m.searchAgain}, nil
}

type setupModel struct {
	ready, missing []SetupRow
	tasks          []TaskRow
	cursor         int
	saved          bool
	searchAgain    bool
	changed        bool
	ask            question
	yes            bool
	soundOn        bool
	sound          ports.SoundPlayer
	width, height  int
}

func newSetup(rows []SetupRow, tasks []TaskRow) setupModel {
	var m setupModel
	for _, r := range rows {
		if r.State.Status == core.StatusReady {
			m.ready = append(m.ready, r)
		} else {
			m.missing = append(m.missing, r)
		}
	}
	if len(m.ready) > 0 {
		m.tasks = tasks
		m.fixTasks()
	}
	return m
}

func (m setupModel) soundLine() int { return len(m.ready) + len(m.tasks) }

func (m setupModel) saveLine() int { return m.soundLine() + 1 }

func (m setupModel) player() ports.SoundPlayer {
	if !m.soundOn {
		return nil
	}
	return m.sound
}

func (m setupModel) searchLine() int { return m.saveLine() + 1 }

func (m setupModel) Init() tea.Cmd { return tea.SetWindowTitle("Zeus") }

func (m setupModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		m.width, m.height = size.Width, size.Height
		return m, nil
	}
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	if m.ask != noQuestion {
		return m.answer(key.String())
	}
	switch key.String() {
	case "up", "k":
		m.cursor = max(m.cursor-1, 0)
		return m, click(m.player())
	case "down", "j":
		m.cursor = min(m.cursor+1, m.searchLine())
		return m, click(m.player())
	case "enter", " ":
		switch {
		case m.cursor == m.soundLine():
			m.soundOn, m.changed = !m.soundOn, true
		case m.cursor == m.saveLine():
			m.ask, m.yes = askSave, true
		case m.cursor == m.searchLine():
			m.searchAgain = true
			return m, tea.Sequence(confirm(m.player()), tea.Quit)
		case m.cursor < len(m.ready):
			row := &m.ready[m.cursor]
			row.Enabled = !row.Enabled
			m.fixTasks()
			m.changed = true
		}
		return m, confirm(m.player())
	case "right", "tab":
		m.change(1)
		return m, click(m.player())
	case "left", "shift+tab":
		m.change(-1)
		return m, click(m.player())
	case "esc":
		if m.changed {
			m.ask, m.yes = askLeave, false
			return m, nil
		}
		return m, tea.Quit
	case "ctrl+c":
		return m, tea.Quit
	}
	return m, nil
}

func (m setupModel) answer(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "left", "right", "tab", "up", "down":
		m.yes = !m.yes
		return m, click(m.player())
	case "y":
		m.yes = true
	case "n", "esc":
		m.yes = false
	case "enter", " ":
	case "ctrl+c":
		return m, tea.Quit
	default:
		return m, nil
	}
	ask := m.ask
	m.ask = noQuestion
	if !m.yes {
		return m, confirm(m.player())
	}
	m.saved = ask == askSave
	return m, tea.Sequence(confirm(m.player()), tea.Quit)
}

func (m setupModel) access(id string) core.Access {
	for _, r := range m.ready {
		if r.ID == id {
			return r.Access
		}
	}
	return core.AccessUnknown
}

func accessLabel(a core.Access) string {
	label := fmt.Sprintf("%-13s", words(string(a)))
	switch a {
	case core.AccessFree:
		return green.Render(label)
	case core.AccessSubscription:
		return violet.Render(label)
	case core.AccessPayPerUse:
		return red.Render(label)
	default:
		return muted.Render(label)
	}
}

func (m setupModel) on(id string) bool {
	for _, r := range m.ready {
		if r.ID == id {
			return r.Enabled
		}
	}
	return false
}

func (m *setupModel) change(step int) {
	switch {
	case m.cursor < len(m.ready):
		row := &m.ready[m.cursor]
		row.Access = cycle(accessOrder, row.Access, step)
	case m.cursor < m.soundLine():
		m.nextChoice(&m.tasks[m.cursor-len(m.ready)], step)
	case m.cursor == m.soundLine():
		m.soundOn = !m.soundOn
	default:
		return
	}
	m.changed = true
}

func (m setupModel) nextChoice(t *TaskRow, step int) {
	n := len(t.Choices)
	for k := 1; k <= n; k++ {
		if i := ((t.Current+step*k)%n + n) % n; m.on(t.Choices[i].ProviderID) {
			t.Current = i
			return
		}
	}
	t.Current = -1
}

func (m setupModel) fixTasks() {
	for i := range m.tasks {
		t := &m.tasks[i]
		if t.Current < 0 || !m.on(t.Choices[t.Current].ProviderID) {
			t.Current = -1
			m.nextChoice(t, 1)
		}
	}
}

func cycle[T comparable](values []T, v T, step int) T {
	for i, x := range values {
		if x == v {
			return values[(i+step+len(values))%len(values)]
		}
	}
	return values[0]
}

func (m setupModel) View() string {
	var b strings.Builder
	line := func(i int, text string) {
		b.WriteString(" " + cursorLine(i == m.cursor, text) + "\n")
	}

	b.WriteString("\n " + accent.Render("Your AIs") + "\n")
	if len(m.ready) == 0 {
		b.WriteString(red.Render("   No AI found yet.") + "\n")
	}
	payPerUse := false
	for i, r := range m.ready {
		state := red.Render("off")
		if r.Enabled {
			state = green.Render("on ")
		}
		line(i, fmt.Sprintf("%s  %-16s %s", state, r.Name, accessLabel(r.Access)))
		payPerUse = payPerUse || (r.Enabled && r.Access == core.AccessPayPerUse)
	}
	if payPerUse {
		b.WriteString(" " + red.Render("Pay-per-use AIs charge for every request.") + "\n")
	}

	if len(m.tasks) > 0 {
		b.WriteString("\n " + accent.Render("Who does each step") + "\n")
		for i, t := range m.tasks {
			who := red.Render("no AI on")
			if t.Current >= 0 {
				c := t.Choices[t.Current]
				who = fmt.Sprintf("%-30s %s", c.Model, accessLabel(m.access(c.ProviderID)))
			}
			line(len(m.ready)+i, fmt.Sprintf("%-16s %s", stepName(t.Type), who))
		}
	}
	if t := m.cursor - len(m.ready); t >= 0 && t < len(m.tasks) {
		b.WriteString("   " + muted.Render(stepName(m.tasks[t].Type)+": "+taskHelp[m.tasks[t].Type]) + "\n")
	}
	sound := red.Render("off")
	if m.soundOn {
		sound = green.Render("on")
	}
	b.WriteString("\n")
	line(m.soundLine(), fmt.Sprintf("%-16s %s", "Sound", sound))
	b.WriteString("\n")
	line(m.saveLine(), "Save")
	line(m.searchLine(), "Search for AIs again "+muted.Render("(unsaved changes are lost)"))

	if len(m.missing) > 0 {
		b.WriteString("\n " + muted.Render("Zeus also works with these. Get one, sign in, then search again:") + "\n")
		for _, r := range m.missing {
			fmt.Fprintf(&b, "   %-16s %s\n", r.Name, muted.Render(r.Website))
		}
	}
	footer := keyHelp("Up/Down", "move", "Left/Right", "change model or plan type", "Enter", "turn AI or sound on or off, or save", "Esc", "cancel")
	if m.ask != noQuestion {
		footer = m.questionBox()
	}
	return fit(strings.TrimRight(b.String(), "\n"), footer, m.width, m.height)
}

func (m setupModel) questionBox() string {
	text := "Save these settings?"
	if m.ask == askLeave {
		text = "Leave without saving your changes?"
	}
	yes, no := "  Yes  ", "  No  "
	if m.yes {
		yes = accent.Reverse(true).Render(yes)
	} else {
		no = accent.Reverse(true).Render(no)
	}
	return box.BorderForeground(lipgloss.Color("220")).Render(text + "\n\n" + yes + "   " + no)
}
