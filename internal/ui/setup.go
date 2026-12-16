package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"zeusai/internal/core"
)

// SetupRow is one provider in the setup screen.
type SetupRow struct {
	ID, Name, Hint string
	State          core.ProviderState
	Enabled        bool
	Access         core.Access
}

// accessOrder is the order Tab cycles through.
var accessOrder = []core.Access{core.AccessSubscription, core.AccessFree, core.AccessPayPerUse, core.AccessUnknown}

// RunSetup shows the setup screen. It returns the edited rows and whether the user saved.
func RunSetup(rows []SetupRow) ([]SetupRow, bool, error) {
	final, err := tea.NewProgram(setupModel{rows: rows}).Run()
	if err != nil {
		return rows, false, fmt.Errorf("setup screen: %w", err)
	}
	m := final.(setupModel)
	return m.rows, m.saved, nil
}

type setupModel struct {
	rows   []SetupRow
	cursor int
	saved  bool
}

func (m setupModel) Init() tea.Cmd { return nil }

func (m setupModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	row := &m.rows[m.cursor]
	switch key.String() {
	case "up", "k":
		m.cursor = max(m.cursor-1, 0)
	case "down", "j":
		m.cursor = min(m.cursor+1, len(m.rows)-1)
	case " ":
		if row.State.Status == core.StatusReady { // only usable providers can be enabled
			row.Enabled = !row.Enabled
		}
	case "tab", "right":
		row.Access = nextAccess(row.Access)
	case "enter":
		m.saved = true
		return m, tea.Quit
	case "esc", "ctrl+c":
		return m, tea.Quit
	}
	return m, nil
}

func (m setupModel) View() string {
	var b strings.Builder
	b.WriteString("\n Zeus found these providers. Select the ones you want to use.\n\n")
	payPerUse := false
	for i, r := range m.rows {
		cursor, box := "  ", "[ ]"
		if i == m.cursor {
			cursor = "> "
		}
		if r.Enabled {
			box = "[x]"
		}
		fmt.Fprintf(&b, " %s%s %-15s %-13s %s\n", cursor, box, r.Name, words(string(r.Access)), statusLabel(r.State.Status))
		if r.State.Status != core.StatusReady && r.Hint != "" {
			fmt.Fprintf(&b, "        %s\n", r.Hint)
		}
		payPerUse = payPerUse || (r.Enabled && r.Access == core.AccessPayPerUse)
	}
	if payPerUse {
		b.WriteString("\n Pay-per-use providers charge for every request.\n")
	}
	b.WriteString("\n Up/Down move   Space toggle   Tab access   Enter save   Esc skip\n")
	return b.String()
}

func nextAccess(a core.Access) core.Access {
	for i, x := range accessOrder {
		if x == a {
			return accessOrder[(i+1)%len(accessOrder)]
		}
	}
	return accessOrder[0]
}
