package ui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const (
	minChipWidth = 20
	maxChipRows  = 3
)

var plusButton = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("0")).Background(lipgloss.Color("220"))

type pickedMsg struct {
	files []string
	err   error
}

func (a *app) pick() tea.Cmd {
	picker := a.info.Files
	if picker == nil {
		return nil
	}
	return func() tea.Msg {
		files, err := picker.Pick()
		return pickedMsg{files, err}
	}
}

func (a *app) attach(msg pickedMsg) {
	if msg.err != nil {
		a.log.note(Error(msg.err.Error()))
		a.refresh()
		return
	}
	for _, f := range msg.files {
		if !slices.Contains(a.files, f) {
			a.files = append(a.files, f)
		}
	}
	a.layout()
}

func shortName(path string, size int) string {
	name := []rune(filepath.Base(path))
	if size = max(size, 1); len(name) <= size {
		return string(name)
	}
	ext := []rune(filepath.Ext(string(name)))
	if len(ext) > size/2 {
		ext = nil
	}
	return string(name[:size-1-len(ext)]) + "…" + string(ext)
}

func (a *app) columns() []int {
	width := a.width - 5
	n := max((width+1)/(minChipWidth+1), 1)
	room := width - (n - 1)
	widths := make([]int, n)
	for i := range widths {
		widths[i] = room / n
		if i < room%n {
			widths[i]++
		}
	}
	return widths
}

func (a *app) perRow() int { return len(a.columns()) }

func (a *app) shownChips() int {
	if most := a.perRow() * maxChipRows; len(a.files) > most {
		return most - 1
	}
	return len(a.files)
}

func (a *app) chips() string {
	if len(a.files) == 0 {
		return ""
	}
	widths := a.columns()
	var cells []string
	for i, f := range a.files[:a.shownChips()] {
		size := widths[i%len(widths)] - 4
		cells = append(cells, plusButton.Render(fmt.Sprintf(" %-*s ✕ ", size, shortName(f, size))))
	}
	if more := len(a.files) - a.shownChips(); more > 0 {
		cells = append(cells, plusButton.Render(fmt.Sprintf(" %-*s ", widths[len(cells)%len(widths)]-2, fmt.Sprintf("+%d more", more))))
	}
	var rows []string
	for len(cells) > 0 {
		n := min(len(widths), len(cells))
		rows = append(rows, strings.Join(cells[:n], " "))
		cells = cells[n:]
	}
	return strings.Join(rows, "\n")
}

func (a *app) chipRows() int {
	if len(a.files) == 0 {
		return 0
	}
	return lipgloss.Height(a.chips())
}

func (a *app) composer() string {
	input := box.Width(a.width - 7).MarginLeft(1).Render(lipgloss.JoinHorizontal(lipgloss.Top, a.input.View(), " ", plusButton.Render(" + ")))
	if chips := a.chips(); chips != "" {
		return lipgloss.NewStyle().MarginLeft(1).Render(chips) + "\n" + input
	}
	return input
}

func (a *app) onComposer(msg tea.MouseMsg) tea.Cmd {
	if msg.Action != tea.MouseActionPress || msg.Button != tea.MouseButtonLeft {
		return nil
	}
	row := msg.Y - a.output.Height
	if input := row - a.chipRows() - 1; input >= 0 && input < a.input.Height() && msg.X >= a.width-10 && msg.X <= a.width-5 {
		return a.pick()
	}
	if row >= a.chipRows() {
		return nil
	}
	start := 1
	for c, width := range a.columns() {
		if i := row*a.perRow() + c; msg.X >= start+width-3 && msg.X < start+width && i < a.shownChips() {
			a.files = slices.Delete(a.files, i, i+1)
			a.layout()
		}
		start += width + 1
	}
	return nil
}

func (a *app) takeFiles(prompt string) (request, shown string) {
	request, shown = prompt, prompt
	var names []string
	for _, f := range a.files {
		request += ` @"` + f + `"`
		names = append(names, filepath.Base(f))
	}
	if len(names) > 0 {
		shown += "\n" + muted.Render("Files: "+strings.Join(names, ", "))
	}
	a.files = nil
	a.layout()
	return request, shown
}
