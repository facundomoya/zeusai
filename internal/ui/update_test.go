package ui

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestUpdateBox(t *testing.T) {
	m := updateModel{current: "0.1.0", latest: "0.2.0"}
	view := plain(m.View())
	for _, want := range []string{"Update available", "Zeus 0.2.0 is ready to install. You have 0.1.0.", "> OK", "Enter update", "Esc not now"} {
		if !strings.Contains(view, want) {
			t.Errorf("the box is missing %q:\n%s", want, view)
		}
	}
	for key, want := range map[tea.KeyType]bool{tea.KeyEnter: true, tea.KeyEsc: false} {
		if next, _ := m.Update(tea.KeyMsg{Type: key}); next.(updateModel).accepted != want {
			t.Errorf("%v accepted = %v, want %v", key, !want, want)
		}
	}
	m.problem = errors.New("the download failed: 404 Not Found")
	if view := plain(m.View()); !strings.Contains(view, "Zeus could not update: the download failed") || !strings.Contains(view, "> Try again") {
		t.Errorf("want the reason and another try:\n%s", view)
	}
}
