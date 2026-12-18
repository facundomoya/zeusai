package ui

import (
	tea "github.com/charmbracelet/bubbletea"

	"zeusai/internal/ports"
)

func click(p ports.SoundPlayer) tea.Cmd { return play(p, ports.SoundPlayer.Click) }

func confirm(p ports.SoundPlayer) tea.Cmd { return play(p, ports.SoundPlayer.Confirm) }

func play(p ports.SoundPlayer, sound func(ports.SoundPlayer)) tea.Cmd {
	if p == nil {
		return nil
	}
	return func() tea.Msg {
		sound(p)
		return nil
	}
}
