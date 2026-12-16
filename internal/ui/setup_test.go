package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"zeusai/internal/core"
)

func press(m setupModel, keys ...tea.KeyMsg) setupModel {
	for _, k := range keys {
		next, _ := m.Update(k)
		m = next.(setupModel)
	}
	return m
}

var (
	down  = tea.KeyMsg{Type: tea.KeyDown}
	tab   = tea.KeyMsg{Type: tea.KeyTab}
	enter = tea.KeyMsg{Type: tea.KeyEnter}
)

var (
	sonnet  = TaskChoice{ProviderID: "claude", ModelID: "sonnet", Model: "Sonnet"}
	haiku   = TaskChoice{ProviderID: "claude", ModelID: "haiku", Model: "Haiku"}
	copilot = TaskChoice{ProviderID: "copilot", Model: "default"}
)

// newModel has Claude Code and Copilot CLI ready, Gemini CLI missing, and one task.
func newModel() setupModel {
	return newSetup([]SetupRow{
		{ID: "claude", Name: "Claude Code", State: core.ProviderState{Status: core.StatusReady}, Access: core.AccessSubscription, Enabled: true},
		{ID: "copilot", Name: "Copilot CLI", State: core.ProviderState{Status: core.StatusReady}, Access: core.AccessSubscription, Enabled: true},
		{ID: "gemini", Name: "Gemini CLI", State: core.ProviderState{Status: core.StatusNotFound}, Website: "geminicli.com"},
	}, []TaskRow{{Type: core.TaskDebug, Choices: []TaskChoice{sonnet, copilot, haiku}}})
}

func TestSetupEnterChangesTheSelectedLine(t *testing.T) {
	m := press(newModel(), enter, tab)
	if m.ready[0].Enabled || m.ready[0].Access != core.AccessFree {
		t.Errorf("enter and tab on an AI gave %+v; want it off with the next plan type", m.ready[0])
	}
	if got := m.tasks[0].Current; got != 1 {
		t.Fatalf("with Claude Code off, debug uses choice %d; want Copilot CLI", got)
	}

	m = press(m, enter, down, down, enter) // Claude Code back on, then the next choice for debug
	if got := m.tasks[0].Choices[m.tasks[0].Current]; got != haiku {
		t.Errorf("enter on the task gave %+v; want Haiku", got)
	}
	if m.saved {
		t.Fatal("changing a line must not save")
	}

	m = press(m, down, enter)
	if m.saved || !strings.Contains(m.View(), "Save these settings?") {
		t.Fatal("enter on Save must ask first")
	}
	m = press(m, enter) // Yes is selected
	if !m.saved {
		t.Error("Yes should save")
	}
}

func TestSetupSaveAnsweredNo(t *testing.T) {
	m := press(newModel(), down, down, down, enter, tab, enter) // Save, then No
	if m.saved || m.ask != noQuestion {
		t.Error("No must close the box without saving")
	}
}

func TestSetupEscAsksOnlyWithChanges(t *testing.T) {
	esc := tea.KeyMsg{Type: tea.KeyEsc}
	if _, cmd := newModel().Update(esc); cmd == nil {
		t.Error("Esc with no changes should leave right away")
	}

	m := press(newModel(), enter, esc)
	if !strings.Contains(m.View(), "Leave without saving") {
		t.Fatal("Esc with changes must ask first")
	}
	m = press(m, enter) // No is selected
	if m.ask != noQuestion || m.saved {
		t.Error("No must keep the user on the screen with their changes")
	}
}

func TestSetupExplainsTheSelectedTask(t *testing.T) {
	m := press(newModel(), down, down)
	if !strings.Contains(m.View(), "debug: finding and fixing errors") {
		t.Error("the selected task is not explained")
	}
}

func TestSetupSearchAgain(t *testing.T) {
	m := press(newModel(), down, down, down, down, down, enter) // the last line; the missing AI cannot be reached
	if !m.searchAgain || m.saved {
		t.Error("enter on the last line should ask to search again without saving")
	}
}

func TestSetupTaskWithEveryAIOff(t *testing.T) {
	m := press(newModel(), enter, down, enter)
	if m.tasks[0].Current != -1 || !strings.Contains(m.View(), "no AI on") {
		t.Error("with every AI off, the task should have no choice")
	}
}

func TestSetupView(t *testing.T) {
	m := newModel()
	m.ready[0].Access = core.AccessPayPerUse
	view := plain(m.View())

	for _, want := range []string{"Your AIs", "Claude Code", "on", "Who does each task", "debug            Sonnet                         pay per use", "Save", "Search for AIs again", "geminicli.com", "Pay-per-use AIs charge"} {
		if !strings.Contains(view, want) {
			t.Errorf("view is missing %q", want)
		}
	}
	if strings.Contains(view, "npm") {
		t.Error("the setup screen must not ask the user to type commands")
	}
}

func TestSetupWithNoAI(t *testing.T) {
	m := newSetup([]SetupRow{{Name: "Claude Code", Website: "code.claude.com"}}, []TaskRow{{Type: core.TaskDebug}})
	m = press(m, enter, enter) // Save, then Yes

	if !strings.Contains(m.View(), "No AI found yet") || strings.Contains(m.View(), "Who does each task") || !m.saved {
		t.Error("with no AI ready, only Save is left to choose")
	}
}
