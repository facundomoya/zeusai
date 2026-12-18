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
	chipWidth   = 20
	chipName    = chipWidth - 4
	maxChipRows = 3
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

func shortName(path string) string {
	name := []rune(filepath.Base(path))
	if len(name) <= chipName {
		return string(name)
	}
	ext := []rune(filepath.Ext(string(name)))
	if len(ext) > chipName/2 {
		ext = nil
	}
	return string(name[:chipName-1-len(ext)]) + "…" + string(ext)
}

func (a *app) perRow() int {
	return max((a.width-5+1)/(chipWidth+1), 1)
}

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
	var cells []string
	for _, f := range a.files[:a.shownChips()] {
		cells = append(cells, plusButton.Render(fmt.Sprintf(" %-*s ✕ ", chipName, shortName(f))))
	}
	if more := len(a.files) - a.shownChips(); more > 0 {
		cells = append(cells, plusButton.Render(fmt.Sprintf(" %-*s ", chipWidth-2, fmt.Sprintf("+%d more", more))))
	}
	var rows []string
	for len(cells) > 0 {
		n := min(a.perRow(), len(cells))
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
	col := msg.X - 1
	i := row*a.perRow() + col/(chipWidth+1)
	if col >= 0 && col%(chipWidth+1) >= chipWidth-3 && col%(chipWidth+1) < chipWidth && i < a.shownChips() {
		a.files = slices.Delete(a.files, i, i+1)
		a.layout()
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
