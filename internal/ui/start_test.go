package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func pressStart(m startModel, keys ...tea.KeyType) startModel {
	for _, k := range keys {
		next, _ := m.Update(tea.KeyMsg{Type: k})
		m = next.(startModel)
	}
	return m
}

func TestStartBeforeConfig(t *testing.T) {
	m := pressStart(newStart(false), tea.KeyUp, tea.KeyEnter)
	if m.choice != StartConfig {
		t.Errorf("choice = %v, want config: init cannot be chosen before config", m.choice)
	}
}

func TestStartAfterConfig(t *testing.T) {
	m := pressStart(newStart(true), tea.KeyEnter)
	if m.choice != StartInit {
		t.Errorf("choice = %v, want init", m.choice)
	}
	m = pressStart(newStart(true), tea.KeyDown, tea.KeyEnter)
	if m.choice != StartConfig {
		t.Errorf("choice = %v, want config", m.choice)
	}
}

func TestStartEscQuits(t *testing.T) {
	if m := pressStart(newStart(true), tea.KeyEsc); m.choice != StartQuit {
		t.Errorf("choice = %v, want quit", m.choice)
	}
}

func TestStartViewShowsOnlyTheMenu(t *testing.T) {
	view := newStart(false).View()
	for _, want := range []string{"███████╗", "init", "> config"} {
		if !strings.Contains(view, want) {
			t.Errorf("view is missing %q", want)
		}
	}
	if strings.Contains(view, "Claude") {
		t.Error("the start screen must not list AIs")
	}
}
