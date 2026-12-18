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
		{"/copy", "copies the last answer, ready to paste with Ctrl+V"},
		{"/clear", "cleans the answers from the screen"},
		{"@file", "attaches a file, like @C:\\photos\\design.png build this screen"},
	}},
	{"Keys", "", [][2]string{
		{"Enter", "runs your request, or builds the plan when it waits for your OK"},
		{"Esc", "stops the AI, cancels a plan, or goes back"},
		{"Up/Down", "brings back the messages you sent before"},
		{"+", "click it at the end of the box to attach files from your PC"},
		{"PgUp/PgDn", "scroll the answers (Fn+Up/Down on many laptops)"},
		{"Scrollbar", "click or drag the bar on the right, or scroll with the touchpad"},
		{"Shift+drag", "selects any text on the screen to copy it"},
		{"Ctrl+C", "quits Zeus"},
	}},
	{"How a request works", "", [][2]string{
		{"plan or answer", "one AI reads your files, answers your question, or plans the change and splits it into tasks"},
		{"you approve", "press Enter to build the plan, or type what to change in it"},
		{"implement", "an AI does each task, one by one"},
		{"tests", "another AI adds tests, runs them and fixes what fails"},
		{"explain", "an AI tells you simply what was done and how to try it"},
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
