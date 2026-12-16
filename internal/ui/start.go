package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// StartChoice is what the user picked on the start screen.
type StartChoice int

const (
	StartQuit StartChoice = iota
	StartInit
	StartConfig
)

// RunStart shows the logo with init and config. init stays dim and cannot be
// chosen until canInit, that is, until config was saved with an AI turned on.
func RunStart(canInit bool) (StartChoice, error) {
	final, err := tea.NewProgram(newStart(canInit), tea.WithAltScreen()).Run()
	if err != nil {
		return StartQuit, fmt.Errorf("start screen: %w", err)
	}
	return final.(startModel).choice, nil
}

type startModel struct {
	canInit       bool
	cursor        StartChoice // StartInit or StartConfig
	choice        StartChoice
	width, height int
}

func newStart(canInit bool) startModel {
	m := startModel{canInit: canInit, cursor: StartInit}
	if !canInit {
		m.cursor = StartConfig
	}
	return m
}

func (m startModel) Init() tea.Cmd { return tea.SetWindowTitle("Zeus") }

func (m startModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyMsg:
		switch msg.String() {
		case "up", "k":
			if m.canInit {
				m.cursor = StartInit
			}
		case "down", "j":
			m.cursor = StartConfig
		case "enter":
			m.choice = m.cursor
			return m, tea.Quit
		case "esc", "ctrl+c", "q":
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m startModel) View() string {
	initLine := cursorLine(m.cursor == StartInit, "init")
	if !m.canInit {
		initLine = "  " + dim.Render("init")
	}
	menu := lipgloss.JoinVertical(lipgloss.Left, initLine, cursorLine(m.cursor == StartConfig, "config"))
	screen := lipgloss.JoinVertical(lipgloss.Center,
		accent.Render(strings.Trim(Logo, "\n")),
		"",
		muted.Render("AI task router"),
		"",
		menu,
		"",
		keyHelp("Up/Down", "move", "Enter", "open", "Esc", "quit"))
	if m.width == 0 {
		return screen
	}
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, screen)
}
