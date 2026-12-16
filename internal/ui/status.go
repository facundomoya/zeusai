package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"zeusai/internal/core"
)

// Zeus uses three colors only: default white for information,
// green for ready, red for anything that needs attention.
var (
	green = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	red   = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
)

// ProviderLine renders one provider row, such as "Claude Code    ready    2.1.0".
func ProviderLine(name string, st core.ProviderState) string {
	return fmt.Sprintf(" %-15s %s %s", name, statusLabel(st.Status), st.Version)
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
