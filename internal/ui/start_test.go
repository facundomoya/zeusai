package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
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

func TestStartHelpShowsTheCommandsAndGoesBack(t *testing.T) {
	m := pressStart(newStart(true), tea.KeyDown, tea.KeyDown, tea.KeyEnter)
	view := plain(m.View())
	for _, want := range []string{"Commands", "/usage", "/memory", "/remember <note>", "/forget", "/move <folder>", "/clear", "Keys", "How a request works", "Esc back"} {
		if !strings.Contains(view, want) {
			t.Errorf("help is missing %q:\n%s", want, view)
		}
	}
	if m.choice != StartQuit {
		t.Error("help must stay on the start screen")
	}
	m = pressStart(m, tea.KeyEsc)
	if m.help || !strings.Contains(plain(m.View()), "> help") {
		t.Error("Esc in help must go back to the menu")
	}
}

func TestStartMovesBetweenTheThreeOptions(t *testing.T) {
	m := pressStart(newStart(true), tea.KeyDown, tea.KeyDown, tea.KeyDown, tea.KeyUp, tea.KeyEnter)
	if m.choice != StartConfig {
		t.Errorf("choice = %v, want config", m.choice)
	}
	if m := pressStart(newStart(false), tea.KeyDown, tea.KeyUp, tea.KeyUp, tea.KeyEnter); m.choice != StartConfig {
		t.Errorf("choice = %v, want config: init cannot be reached before config", m.choice)
	}
}

func TestStartPlaysSounds(t *testing.T) {
	var played []string
	var m tea.Model = startModel{canInit: true, cursor: StartInit, sound: fakeSound{&played}}
	for _, k := range []tea.KeyType{tea.KeyDown, tea.KeyUp, tea.KeyEnter} {
		var cmd tea.Cmd
		m, cmd = m.Update(tea.KeyMsg{Type: k})
		playAll(cmd)
	}
	if strings.Join(played, " ") != "click click confirm" {
		t.Errorf("played %v, want click click confirm", played)
	}
}

func TestHelpScrollsInASmallTerminal(t *testing.T) {
	m := newStart(true)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 70, Height: 18})
	m = pressStart(next.(startModel), tea.KeyDown, tea.KeyDown, tea.KeyEnter)
	seen := ""
	for range 40 {
		view := plain(m.View())
		if h := lipgloss.Height(view); h > 18 {
			t.Fatalf("help is %d lines in an 18 line window", h)
		}
		if w := lipgloss.Width(view); w > 70 {
			t.Fatalf("help is %d columns in a 70 column window", w)
		}
		seen += view
		m = pressStart(m, tea.KeyDown)
	}
	for _, want := range []string{"███████╗", "/usage", "/clear", "Ctrl+C", "explain", "Up/Down scroll"} {
		if !strings.Contains(seen, want) {
			t.Errorf("scrolling help never shows %q", want)
		}
	}
}

func TestStartFitsAShortTerminal(t *testing.T) {
	next, _ := newStart(true).Update(tea.WindowSizeMsg{Width: 60, Height: 10})
	view := plain(next.(startModel).View())
	if h := lipgloss.Height(view); h > 10 || !strings.Contains(view, "ZEUS") || !strings.Contains(view, "> init") {
		t.Errorf("in a short window the menu must fit with a small title, %d lines:\n%s", h, view)
	}
}
