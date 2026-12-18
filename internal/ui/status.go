package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"zeusai/internal/core"
)

var (
	accent = lipgloss.NewStyle().Foreground(lipgloss.Color("220"))
	muted  = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	green  = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	violet = lipgloss.NewStyle().Foreground(lipgloss.Color("165"))
	red    = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	dim    = lipgloss.NewStyle().Faint(true)

	box = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("240")).Padding(0, 1)
)

func keyHelp(pairs ...string) string {
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, accent.Render(pairs[i])+" "+muted.Render(pairs[i+1]))
	}
	return " " + strings.Join(parts, "   ")
}

func cursorLine(selected bool, text string) string {
	if selected {
		return accent.Render("> " + text)
	}
	return "  " + text
}

func ProviderLine(name string, st core.ProviderState) string {
	detail := st.Version
	if st.Status == core.StatusLimitReached && !st.ResetAt.IsZero() {
		detail = red.Render("until " + st.ResetAt.Local().Format("Jan 2 15:04"))
	}
	return fmt.Sprintf(" %-16s %s %s", name, statusLabel(st.Status), detail)
}

func statusLabel(s core.Status) string {
	label := fmt.Sprintf("%-15s", words(string(s)))
	switch s {
	case core.StatusReady:
		return green.Render(label)
	case core.StatusDisabled:
		return label
	default:
		return red.Render(label)
	}
}

func words(s string) string {
	return strings.ReplaceAll(s, "_", " ")
}

func Error(msg string) string {
	return red.Render(" " + msg)
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}
