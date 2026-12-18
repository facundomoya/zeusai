package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func (a *app) scrolls() bool { return a.output.TotalLineCount() > a.output.Height }

func (a *app) thumb() (top, size int) {
	height, total := a.output.Height, a.output.TotalLineCount()
	size = max(height*height/total, 1)
	return (height - size) * a.output.YOffset / (total - height), size
}

func (a *app) moveThumb(top int) {
	height, total := a.output.Height, a.output.TotalLineCount()
	_, size := a.thumb()
	if size >= height {
		return
	}
	top = min(max(top, 0), height-size)
	a.output.SetYOffset((top*(total-height) + (height-size)/2) / (height - size))
}

func (a *app) scrollbar() string {
	if !a.scrolls() {
		return strings.Repeat(" \n", a.output.Height-1) + " "
	}
	top, size := a.thumb()
	lines := make([]string, a.output.Height)
	for i := range lines {
		lines[i] = muted.Render("│")
		if i >= top && i < top+size {
			lines[i] = accent.Render("┃")
		}
	}
	return strings.Join(lines, "\n")
}

func (a *app) onScrollbar(msg tea.MouseMsg) bool {
	row := msg.Y
	switch {
	case msg.Action == tea.MouseActionRelease:
		wasDragging := a.dragging
		a.dragging = false
		return wasDragging
	case msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft && msg.X >= a.output.Width-1 && row >= 0 && row < a.output.Height:
		if !a.scrolls() {
			return true
		}
		top, size := a.thumb()
		if row < top || row >= top+size {
			a.moveThumb(row - size/2)
			top, _ = a.thumb()
		}
		a.dragging, a.grab = true, row-top
	case msg.Action == tea.MouseActionMotion && a.dragging:
		a.moveThumb(row - a.grab)
	default:
		return false
	}
	return true
}
