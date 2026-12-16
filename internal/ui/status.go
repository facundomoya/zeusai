package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"zeusai/internal/core"
)

// Zeus's colors: gold for Zeus itself and what the user can act on, gray for
// help text, green for ready and free, violet for subscriptions, red for
// anything that needs attention or costs per use.
var (
	accent = lipgloss.NewStyle().Foreground(lipgloss.Color("220"))
	muted  = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	green  = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	violet = lipgloss.NewStyle().Foreground(lipgloss.Color("165"))
	red    = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	dim    = lipgloss.NewStyle().Faint(true) // what cannot be chosen yet

	box = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("240")).Padding(0, 1)
)

// keyHelp renders pairs of key and action, such as "Enter run", with the keys in gold.
func keyHelp(pairs ...string) string {
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, accent.Render(pairs[i])+" "+muted.Render(pairs[i+1]))
	}
	return " " + strings.Join(parts, "   ")
}

// cursorLine renders a menu line, in gold with "> " when the cursor is on it.
func cursorLine(selected bool, text string) string {
	if selected {
		return accent.Render("> " + text)
	}
	return "  " + text
}

// ProviderLine renders one provider row, such as "Claude Code    ready    2.1.0".
func ProviderLine(name string, st core.ProviderState) string {
	return fmt.Sprintf(" %-16s %s %s", name, statusLabel(st.Status), st.Version)
}

// statusLabel returns the padded, colored status text.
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

// words turns "not_signed_in" into "not signed in".
func words(s string) string {
	return strings.ReplaceAll(s, "_", " ")
}

// Error renders a message that needs the user's attention.
func Error(msg string) string {
	return red.Render(" " + msg)
}
