package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

var selectedStyle = lipgloss.NewStyle().Reverse(true)

type spot struct{ line, col int }

func (a *app) onSelection(msg tea.MouseMsg) bool {
	at := spot{a.output.YOffset + min(max(msg.Y, 0), a.output.Height-1), max(msg.X, 0)}
	switch {
	case msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft:
		a.selecting, a.selFrom, a.selTo = true, at, at
	case msg.Action == tea.MouseActionMotion && a.selecting:
		a.selTo = at
	case msg.Action == tea.MouseActionRelease && a.selecting:
		a.selecting = false
		a.copySelection()
		a.selFrom = a.selTo
	default:
		return false
	}
	return true
}

func (a *app) selection() (from, to spot) {
	from, to = a.selFrom, a.selTo
	if to.line < from.line || (to.line == from.line && to.col < from.col) {
		from, to = to, from
	}
	return from, to
}

func (a *app) span(line int) (left, right int, ok bool) {
	from, to := a.selection()
	if from == to || line < from.line || line > to.line {
		return 0, 0, false
	}
	left, right = 0, a.output.Width
	if line == from.line {
		left = from.col
	}
	if line == to.line {
		right = to.col + 1
	}
	return left, right, left < right
}

func (a *app) copySelection() {
	from, to := a.selection()
	if from == to || a.info.Clipboard == nil {
		return
	}
	lines := strings.Split(ansi.Strip(a.content), "\n")
	var picked []string
	for i := from.line; i <= to.line && i < len(lines); i++ {
		left, right, _ := a.span(i)
		picked = append(picked, clean(ansi.Cut(lines[i], left, right)))
	}
	text := strings.Trim(strings.Join(picked, "\n"), "\n")
	if text == "" {
		return
	}
	if err := a.info.Clipboard.Copy(text); err != nil {
		a.notice = Error(err.Error())
		return
	}
	a.notice = green.Render("Copied the selection. Paste it anywhere with Ctrl+V.")
}

func clean(line string) string {
	line = strings.TrimPrefix(line, " ")
	line = strings.TrimPrefix(strings.TrimPrefix(line, "▌"), " ")
	line = strings.TrimPrefix(strings.TrimPrefix(line, "│"), " ")
	line = strings.TrimRight(strings.TrimSuffix(strings.TrimRight(line, " "), "│"), " ")
	if strings.Trim(line, "╭╮╰╯─ ") == "" {
		return ""
	}
	return line
}

func (a *app) highlight(view string) string {
	if !a.selecting {
		return view
	}
	lines := strings.Split(view, "\n")
	for row, line := range lines {
		left, right, ok := a.span(a.output.YOffset + row)
		if !ok {
			continue
		}
		plain := ansi.Strip(line)
		lines[row] = ansi.Cut(plain, 0, left) + selectedStyle.Render(ansi.Cut(plain, left, right)) + ansi.Cut(plain, right, ansi.StringWidth(plain))
	}
	return strings.Join(lines, "\n")
}
