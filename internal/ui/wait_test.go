package ui

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestLoadingBar(t *testing.T) {
	tests := []struct {
		frame int
		want  string
	}{
		{0, "▰▰▰▱▱▱▱"},
		{1, "▱▰▰▰▱▱▱"},
		{4, "▱▱▱▱▰▰▰"},
		{5, "▱▱▱▰▰▰▱"},
	}
	for _, tt := range tests {
		if got := loadingBar(tt.frame); got != tt.want {
			t.Errorf("loadingBar(%d) = %q, want %q", tt.frame, got, tt.want)
		}
	}
}

func TestWaitShowsZeusUntilTheWorkIsDone(t *testing.T) {
	var m tea.Model = waitModel{label: "Getting your AIs ready"}
	if view := plain(m.View()); !strings.Contains(view, "ZEUS ▰▰▰▱▱▱▱") || !strings.Contains(view, "Getting your AIs ready") {
		t.Errorf("the loading screen is missing the Zeus bar:\n%s", view)
	}
	m, _ = m.Update(tickMsg{})
	if !strings.Contains(plain(m.View()), "ZEUS ▱▰▰▰▱▱▱") {
		t.Error("the bar must move each tick")
	}
	failed := errors.New("scan failed")
	m, cmd := m.Update(workDoneMsg{failed})
	if m.(waitModel).err != failed || cmd == nil {
		t.Error("when the work ends, the screen must close with its error")
	}
}
