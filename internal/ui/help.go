package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

var panel = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("240")).Padding(1, 2)

var helpSections = []struct {
	title, note string
	rows        [][2]string
}{
	{"Commands", "type them in init and press Enter", [][2]string{
		{"/usage", "what you used of each AI and how much of your plan is left"},
		{"/memory", "what Zeus remembers about this project"},
		{"/remember <note>", "a note every AI gets with its tasks in this project"},
		{"/forget", "clears this project's memory, type it twice to confirm"},
		{"/move <folder>", "work in another folder, like /move C:\\projects\\shop"},
		{"/undo", "puts back the files the last request changed, only in a git repository"},
		{"/copy", "copies the last answer, ready to paste with Ctrl+V"},
		{"/clear", "cleans the answers from the screen"},
		{"@file", "attaches a file, like @C:\\photos\\design.png build this screen"},
	}},
	{"Keys", "", [][2]string{
		{"Enter", "runs your request, or builds the spec when it waits for your OK"},
		{"Esc", "stops the AI, cancels a spec or a question, or goes back"},
		{"Up/Down", "brings back the messages you sent before"},
		{"+", "click it at the end of the box to attach files from your PC"},
		{"PgUp/PgDn", "scroll the answers (Fn+Up/Down on many laptops)"},
		{"Scrollbar", "click or drag the bar on the right, or scroll with the touchpad"},
		{"drag", "selects text in the conversation and copies it, ready to paste with Ctrl+V"},
		{"Ctrl+C", "quits Zeus"},
	}},
	{"How a request works", "", [][2]string{
		{"understand", "one AI reads your request, the code and your files; it answers questions or asks what it needs"},
		{"short path", "a small, low risk change goes straight to build in one go, with no spec, no OK and no close"},
		{"spec", "a big or risky change gets a spec in .zeus/specs: press Enter to build it, or type what to change"},
		{"build", "an AI writes the test first and then the code, one task at a time"},
		{"verify", "another AI, or another model of the same one, proves every check; what fails goes back to build, up to 2 rounds"},
		{"close", "what was verified, what is pending and the next step"},
	}},
}

func helpScreen(width int) string {
	text := min(max(width-6, 40), 90)
	describe := lipgloss.NewStyle().Width(text - 21)
	var b strings.Builder
	for i, s := range helpSections {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(lipgloss.NewStyle().Width(text).Render(accent.Bold(true).Render(s.title) + "  " + muted.Render(s.note)))
		b.WriteString("\n")
		for _, r := range s.rows {
			b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, "  "+accent.Render(fmt.Sprintf("%-18s", r[0]))+" ", describe.Render(r[1])) + "\n")
		}
	}
	return lipgloss.JoinVertical(lipgloss.Center,
		accent.Render(strings.Trim(Logo, "\n")),
		"",
		panel.Render(strings.TrimRight(b.String(), "\n")))
}
