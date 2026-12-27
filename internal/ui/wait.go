package ui

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const loadingWidth = 7

func loadingBar(frame int) string {
	steps := loadingWidth - 3
	pos := frame % (2 * steps)
	if pos > steps {
		pos = 2*steps - pos
	}
	return strings.Repeat("▱", pos) + "▰▰▰" + strings.Repeat("▱", steps-pos)
}

type workDoneMsg struct{ err error }

type waitModel struct {
	label         string
	work          func() error
	frame         int
	err           error
	width, height int
}

func Wait(label string, work func() error) error {
	final, err := tea.NewProgram(waitModel{label: label, work: work}, tea.WithAltScreen()).Run()
	if err != nil {
		return fmt.Errorf("loading screen: %w", err)
	}
	return final.(waitModel).err
}

func (m waitModel) Init() tea.Cmd {
	return tea.Batch(func() tea.Msg { return workDoneMsg{m.work()} }, tick())
}

func (m waitModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tickMsg:
		m.frame++
		return m, tick()
	case tea.KeyMsg:
		if msg.Type == tea.KeyCtrlC {
			m.err = context.Canceled
			return m, tea.Quit
		}
	case workDoneMsg:
		m.err = msg.err
		return m, tea.Quit
	}
	return m, nil
}

func (m waitModel) View() string {
	return centered(m.width, m.height, lipgloss.JoinVertical(lipgloss.Center,
		accent.Render(strings.Trim(Logo, "\n")),
		"",
		accent.Render("ZEUS "+loadingBar(m.frame)),
		"",
		muted.Render(m.label)))
}
