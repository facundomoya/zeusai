package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type updateModel struct {
	current, latest string
	problem         error
	accepted        bool
	width, height   int
}

func AskUpdate(current, latest string, problem error) (bool, error) {
	final, err := tea.NewProgram(updateModel{current: current, latest: latest, problem: problem}, tea.WithAltScreen()).Run()
	if err != nil {
		return false, fmt.Errorf("update screen: %w", err)
	}
	return final.(updateModel).accepted, nil
}

func (m updateModel) Init() tea.Cmd { return tea.SetWindowTitle("Zeus") }

func (m updateModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyEnter:
			m.accepted = true
			return m, tea.Quit
		case tea.KeyEsc, tea.KeyCtrlC:
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m updateModel) View() string {
	button, skip := "OK", "not now"
	lines := []string{accent.Bold(true).Render("Update available"), "", fmt.Sprintf("Zeus %s is ready to install. You have %s.", m.latest, m.current)}
	if m.problem != nil {
		button, skip = "Try again", "open Zeus without updating"
		lines = append(lines, "", red.Width(50).Align(lipgloss.Center).Render("Zeus could not update: "+m.problem.Error()))
	}
	lines = append(lines, "", cursorLine(true, button))
	return centered(m.width, m.height, lipgloss.JoinVertical(lipgloss.Center,
		accent.Render(strings.Trim(Logo, "\n")),
		"",
		panel.Render(lipgloss.JoinVertical(lipgloss.Center, lines...)),
		"",
		keyHelp("Enter", "update", "Esc", skip)))
}
