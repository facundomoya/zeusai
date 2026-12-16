package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"zeusai/internal/core"
)

// SetupRow is one AI in the setup screen.
type SetupRow struct {
	ID, Name, Website string
	State             core.ProviderState
	Enabled           bool
	Access            core.Access
}

// TaskRow is one kind of task in the setup screen, with the AIs and models
// that can run it, best first. Current is the chosen one, or -1 when none is on.
type TaskRow struct {
	Type    core.TaskType
	Choices []TaskChoice
	Current int
}

// TaskChoice is a model that can run a kind of task, and the AI that runs it.
type TaskChoice struct {
	ProviderID, ModelID, Model string
}

var (
	accessOrder = []core.Access{core.AccessSubscription, core.AccessFree, core.AccessPayPerUse, core.AccessUnknown}

	taskHelp = map[core.TaskType]string{
		core.TaskArchitecture: "planning how a program or a big part of it is built",
		core.TaskDebug:        "finding and fixing errors",
		core.TaskRefactor:     "cleaning up or reorganizing code without changing what it does",
		core.TaskFeature:      "adding something new",
		core.TaskTests:        "writing or fixing tests",
		core.TaskDocs:         "writing documentation, such as a README",
		core.TaskCommit:       "writing commit messages",
		core.TaskExplain:      "explaining code or how something works",
		core.TaskSmall:        "short questions and quick changes",
		core.TaskDataAnalysis: "exploring data, such as CSV files and charts",
		core.TaskSQL:          "writing and fixing database queries",
		core.TaskDataPipeline: "moving and transforming data between systems",
		core.TaskML:           "machine learning models",
	}
)

// question is what the Yes/No box asks before an action.
type question int

const (
	noQuestion question = iota
	askSave
	askLeave // leave without saving the changes
)

// SetupResult is what the user did on the setup screen: the ready AIs and the
// tasks as edited, and whether they saved or asked to search for AIs again.
type SetupResult struct {
	Ready       []SetupRow
	Tasks       []TaskRow
	Saved       bool
	SearchAgain bool
}

// RunSetup shows the setup screen: the AIs that are ready, which one runs each
// kind of task, and the rest with their websites.
func RunSetup(rows []SetupRow, tasks []TaskRow) (SetupResult, error) {
	final, err := tea.NewProgram(newSetup(rows, tasks), tea.WithAltScreen()).Run()
	if err != nil {
		return SetupResult{}, fmt.Errorf("setup screen: %w", err)
	}
	m := final.(setupModel)
	return SetupResult{Ready: m.ready, Tasks: m.tasks, Saved: m.saved, SearchAgain: m.searchAgain}, nil
}

// setupModel's lines, top to bottom: one per ready AI, one per task, save, search again.
type setupModel struct {
	ready, missing []SetupRow
	tasks          []TaskRow
	cursor         int
	saved          bool
	searchAgain    bool
	changed        bool
	ask            question
	yes            bool // the answer selected in the Yes/No box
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

func (m setupModel) saveLine() int { return len(m.ready) + len(m.tasks) }

func (m setupModel) searchLine() int { return m.saveLine() + 1 }

func (m setupModel) Init() tea.Cmd { return tea.SetWindowTitle("Zeus") }

func (m setupModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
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
	case "down", "j":
		m.cursor = min(m.cursor+1, m.searchLine())
	case "enter", " ":
		switch {
		case m.cursor == m.saveLine():
			m.ask, m.yes = askSave, true
		case m.cursor == m.searchLine():
			m.searchAgain = true
			return m, tea.Quit
		case m.cursor < len(m.ready):
			row := &m.ready[m.cursor]
			row.Enabled = !row.Enabled
			m.fixTasks()
			m.changed = true
		default:
			m.nextChoice(&m.tasks[m.cursor-len(m.ready)])
			m.changed = true
		}
	case "tab", "right":
		if m.cursor < len(m.ready) {
			row := &m.ready[m.cursor]
			row.Access = next(accessOrder, row.Access)
			m.changed = true
		}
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

// answer handles the keys while the Yes/No box is open.
func (m setupModel) answer(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "left", "right", "tab", "up", "down":
		m.yes = !m.yes
		return m, nil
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
		return m, nil
	}
	m.saved = ask == askSave
	return m, tea.Quit
}

// access returns how the user pays for the AI.
func (m setupModel) access(id string) core.Access {
	for _, r := range m.ready {
		if r.ID == id {
			return r.Access
		}
	}
	return core.AccessUnknown
}

// accessLabel shows how an AI is paid for: free in green, subscription in
// violet, pay per use in red.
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

// on reports whether the AI is ready and turned on.
func (m setupModel) on(id string) bool {
	for _, r := range m.ready {
		if r.ID == id {
			return r.Enabled
		}
	}
	return false
}

// nextChoice moves the task to its next choice whose AI is on.
func (m setupModel) nextChoice(t *TaskRow) {
	for k := 1; k <= len(t.Choices); k++ {
		if i := (t.Current + k) % len(t.Choices); m.on(t.Choices[i].ProviderID) {
			t.Current = i
			return
		}
	}
	t.Current = -1
}

// fixTasks gives every task whose AI is off the best choice that is on.
func (m setupModel) fixTasks() {
	for i := range m.tasks {
		t := &m.tasks[i]
		if t.Current < 0 || !m.on(t.Choices[t.Current].ProviderID) {
			t.Current = -1
			m.nextChoice(t)
		}
	}
}

// next returns the value after v in values, starting over at the end.
func next[T comparable](values []T, v T) T {
	for i, x := range values {
		if x == v {
			return values[(i+1)%len(values)]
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
		b.WriteString("\n " + accent.Render("Who does each task") + "\n")
		for i, t := range m.tasks {
			who := red.Render("no AI on")
			if t.Current >= 0 {
				c := t.Choices[t.Current]
				who = fmt.Sprintf("%-30s %s", c.Model, accessLabel(m.access(c.ProviderID)))
			}
			line(len(m.ready)+i, fmt.Sprintf("%-16s %s", words(string(t.Type)), who))
		}
	}
	if t := m.cursor - len(m.ready); t >= 0 && t < len(m.tasks) {
		b.WriteString("   " + muted.Render(words(string(m.tasks[t].Type))+": "+taskHelp[m.tasks[t].Type]) + "\n")
	}
	b.WriteString("\n")
	line(m.saveLine(), "Save")
	line(m.searchLine(), "Search for AIs again "+muted.Render("(unsaved changes are lost)"))

	if len(m.missing) > 0 {
		b.WriteString("\n " + muted.Render("Zeus also works with these. Get one, sign in, then search again:") + "\n")
		for _, r := range m.missing {
			fmt.Fprintf(&b, "   %-16s %s\n", r.Name, muted.Render(r.Website))
		}
	}
	if m.ask != noQuestion {
		b.WriteString("\n" + m.questionBox() + "\n")
		return b.String()
	}
	b.WriteString("\n" + keyHelp("Up/Down", "move", "Enter", "change or save", "Tab", "plan type", "Esc", "cancel") + "\n")
	return b.String()
}

// questionBox asks Yes or No; the selected answer is in gold.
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
