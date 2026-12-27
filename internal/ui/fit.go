package ui

import (
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func fit(body, footer string, width, height int) string {
	if width > 0 {
		wrap := lipgloss.NewStyle().Width(width)
		body, footer = wrap.Render(body), wrap.Render(footer)
	}
	lines := strings.Split(body, "\n")
	room := max(height-lipgloss.Height(footer)-1, 1)
	if height > 0 && len(lines) > room {
		focus := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(ansi.Strip(l), " > ") })
		top := min(max(focus-room/2, 0), len(lines)-room)
		lines = lines[top : top+room]
	}
	return strings.Join(lines, "\n") + "\n\n" + footer
}
