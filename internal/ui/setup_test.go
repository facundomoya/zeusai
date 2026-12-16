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
	space = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
	tab   = tea.KeyMsg{Type: tea.KeyTab}
	enter = tea.KeyMsg{Type: tea.KeyEnter}
)

func newModel() setupModel {
	return setupModel{rows: []SetupRow{
		{Name: "Claude Code", State: core.ProviderState{Status: core.StatusReady}, Access: core.AccessSubscription},
		{Name: "Copilot CLI", State: core.ProviderState{Status: core.StatusNotFound}, Hint: "Install it"},
	}}
}

func TestSetupKeys(t *testing.T) {
	m := press(newModel(), space)
	if !m.rows[0].Enabled {
		t.Error("space should enable a ready provider")
	}

	m = press(m, down, space)
	if m.rows[1].Enabled {
		t.Error("space must not enable a provider that is not ready")
	}

	m = press(m, tab)
	if m.rows[1].Access != core.AccessSubscription {
		t.Errorf("tab from empty access = %q, want subscription", m.rows[1].Access)
	}

	m = press(m, enter)
	if !m.saved {
		t.Error("enter should save")
	}
}

func TestSetupView(t *testing.T) {
	m := newModel()
	m.rows[0].Enabled = true
	m.rows[0].Access = core.AccessPayPerUse
	view := m.View()

	for _, want := range []string{"[x] Claude Code", "Install it", "Pay-per-use providers charge"} {
		if !strings.Contains(view, want) {
			t.Errorf("view is missing %q", want)
		}
	}
}
