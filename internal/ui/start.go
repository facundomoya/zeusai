package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"zeusai/internal/ports"
)

type StartChoice int

const (
	StartQuit StartChoice = iota
	StartInit
	StartConfig
	StartHelp
)

func RunStart(canInit bool, sound ports.SoundPlayer) (StartChoice, error) {
	m := newStart(canInit)
	m.sound = sound
	final, err := tea.NewProgram(m, tea.WithAltScreen()).Run()
	if err != nil {
		return StartQuit, fmt.Errorf("start screen: %w", err)
	}
	return final.(startModel).choice, nil
}

type startModel struct {
	canInit       bool
	help          bool
	sound         ports.SoundPlayer
	cursor        StartChoice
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
		case "esc", "q":
			if m.help {
				m.help = false
				return m, nil
			}
			return m, tea.Quit
		case "ctrl+c":
			return m, tea.Quit
		}
		if m.help {
			return m, nil
		}
		switch msg.String() {
		case "up", "k":
			if m.cursor > StartInit && (m.canInit || m.cursor > StartConfig) {
				m.cursor--
			}
			return m, click(m.sound)
		case "down", "j":
			m.cursor = min(m.cursor+1, StartHelp)
			return m, click(m.sound)
		case "enter":
			if m.cursor == StartHelp {
				m.help = true
				return m, confirm(m.sound)
			}
			m.choice = m.cursor
			return m, tea.Sequence(confirm(m.sound), tea.Quit)
		}
	}
	return m, nil
}

func (m startModel) View() string {
	if m.help {
		return centered(m.width, m.height, helpScreen())
	}
	initLine := cursorLine(m.cursor == StartInit, "init")
	if !m.canInit {
		initLine = "  " + dim.Render("init")
	}
	menu := lipgloss.JoinVertical(lipgloss.Left, initLine, cursorLine(m.cursor == StartConfig, "config"), cursorLine(m.cursor == StartHelp, "help"))
	return centered(m.width, m.height, lipgloss.JoinVertical(lipgloss.Center,
		accent.Render(strings.Trim(Logo, "\n")),
		"",
		muted.Render("AI task router"),
		"",
		menu,
		"",
		keyHelp("Up/Down", "move", "Enter", "open", "Esc", "quit")))
}

func centered(width, height int, screen string) string {
	if width == 0 {
		return screen
	}
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, screen)
}
