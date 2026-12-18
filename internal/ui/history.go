package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

type entryKind int

const (
	note entryKind = iota
	yours
	answer
)

type entry struct {
	kind  entryKind
	title string
	text  string
}

var (
	yourBar   = lipgloss.NewStyle().Border(lipgloss.Border{Left: "▌"}, false, false, false, true).BorderForeground(lipgloss.Color("165")).PaddingLeft(1)
	answerBar = lipgloss.NewStyle().Border(lipgloss.Border{Left: "▌"}, false, false, false, true).BorderForeground(lipgloss.Color("220")).PaddingLeft(1)
)

type history []entry

func (h *history) add(kind entryKind, title, text string) {
	*h = append(*h, entry{kind: kind, title: title, text: text})
}

func (h *history) write(text string) {
	if len(*h) == 0 {
		h.add(note, "", "")
	}
	(*h)[len(*h)-1].text += text
}

func (h *history) note(text string) {
	if n := len(*h); n > 0 && (*h)[n-1].kind == note {
		(*h)[n-1].text += "\n" + text
		return
	}
	h.add(note, "", text)
}

func (h history) lastAnswer() string {
	for i := len(h) - 1; i >= 0; i-- {
		if h[i].kind == answer && strings.TrimSpace(h[i].text) != "" {
			return strings.TrimSpace(h[i].text)
		}
	}
	return ""
}

func (h history) render(width int) string {
	var parts []string
	named := false
	for _, e := range h {
		text := strings.Trim(e.text, "\n")
		switch e.kind {
		case yours:
			named = false
			parts = append(parts, yourBar.Width(width-1).Render(violet.Bold(true).Render("You")+"\n"+text))
		case answer:
			body := strings.TrimRight(pretty(text, width-3), "\n")
			if body == "" {
				body = muted.Render("...")
			}
			title := accent.Render(e.title) + "\n\n" + body
			if !named {
				title, named = accent.Bold(true).Render("Zeus")+"\n"+title, true
			}
			parts = append(parts, answerBar.Width(width-1).Render(title))
		default:
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, "\n\n")
}
