package ui

import (
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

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
	right = tea.KeyMsg{Type: tea.KeyRight}
	left  = tea.KeyMsg{Type: tea.KeyLeft}
)

var (
	sonnet  = TaskChoice{ProviderID: "claude", ModelID: "sonnet", Model: "Sonnet"}
	haiku   = TaskChoice{ProviderID: "claude", ModelID: "haiku", Model: "Haiku"}
	copilot = TaskChoice{ProviderID: "copilot", Model: "default"}
)

func newModel() setupModel {
	return newSetup([]SetupRow{
		{ID: "claude", Name: "Claude Code", State: core.ProviderState{Status: core.StatusReady}, Access: core.AccessSubscription, Enabled: true},
		{ID: "copilot", Name: "Copilot CLI", State: core.ProviderState{Status: core.StatusReady}, Access: core.AccessSubscription, Enabled: true},
		{ID: "codex", Name: "Codex CLI", State: core.ProviderState{Status: core.StatusNotFound}, Website: "chatgpt.com/codex"},
	}, []TaskRow{{Type: core.TaskBuild, Choices: []TaskChoice{sonnet, copilot, haiku}}})
}

func TestSetupKeysChangeTheSelectedLine(t *testing.T) {
	m := press(newModel(), enter, tab)
	if m.ready[0].Enabled || m.ready[0].Access != core.AccessFree {
		t.Errorf("enter and tab on an AI gave %+v; want it off with the next plan type", m.ready[0])
	}
	if got := m.tasks[0].Current; got != 1 {
		t.Fatalf("with Claude Code off, debug uses choice %d; want Copilot CLI", got)
	}

	m = press(m, enter, down, down, enter)
	choice := func() TaskChoice { return m.tasks[0].Choices[m.tasks[0].Current] }
	if choice() != copilot {
		t.Errorf("enter on a task changed it to %+v; only the arrows change models", choice())
	}
	for _, step := range []struct {
		key  tea.KeyMsg
		want TaskChoice
	}{{right, haiku}, {right, sonnet}, {left, haiku}, {left, copilot}} {
		if m = press(m, step.key); choice() != step.want {
			t.Errorf("%s gave %+v; want %+v", step.key, choice(), step.want)
		}
	}
	if m.saved {
		t.Fatal("changing a line must not save")
	}

	m = press(m, down, down, enter)
	if m.saved || !strings.Contains(m.View(), "Save these settings?") {
		t.Fatal("enter on Save must ask first")
	}
	m = press(m, enter)
	if !m.saved {
		t.Error("Yes should save")
	}
}

func TestSetupSaveAnsweredNo(t *testing.T) {
	m := press(newModel(), down, down, down, enter, tab, enter)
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
	m = press(m, enter)
	if m.ask != noQuestion || m.saved {
		t.Error("No must keep the user on the screen with their changes")
	}
}

func TestSetupExplainsTheSelectedTask(t *testing.T) {
	m := press(newModel(), down, down)
	if !strings.Contains(m.View(), "build: writes the test first and then the code, one task at a time") {
		t.Error("the selected task is not explained")
	}
}

func TestSetupSearchAgain(t *testing.T) {
	m := press(newModel(), down, down, down, down, down, enter)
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
	view := plain(m.View())

	for _, want := range []string{"Your AIs", "Claude Code", "on", "Who does each step", "Save", "Search for AIs again", "chatgpt.com/codex"} {
		if !strings.Contains(view, want) {
			t.Errorf("view is missing %q", want)
		}
	}
	if strings.Contains(view, "npm") {
		t.Error("the setup screen must not ask the user to type commands")
	}
}

func TestSetupWithNoAI(t *testing.T) {
	m := newSetup([]SetupRow{{Name: "Claude Code", Website: "code.claude.com"}}, []TaskRow{{Type: core.TaskBuild}})
	m = press(m, down, enter, enter)

	if !strings.Contains(m.View(), "No AI found yet") || strings.Contains(m.View(), "Who does each task") || !m.saved {
		t.Error("with no AI ready, only sound and Save are left to choose")
	}
}

func TestSetupNamesTheFirstStepLikeTheMainScreen(t *testing.T) {
	m := newSetup([]SetupRow{{ID: "claude", Name: "Claude Code", State: core.ProviderState{Status: core.StatusReady}, Enabled: true}},
		[]TaskRow{{Type: core.TaskUnderstand, Choices: []TaskChoice{sonnet}}})
	view := plain(press(m, down).View())
	if !strings.Contains(view, "understand       Sonnet") || !strings.Contains(view, "understand: reads your request and the code") || strings.Contains(view, "architecture") {
		t.Errorf("config must call the first step understand:\n%s", view)
	}
}

type fakeSound struct{ played *[]string }

func (f fakeSound) Click()   { *f.played = append(*f.played, "click") }
func (f fakeSound) Confirm() { *f.played = append(*f.played, "confirm") }

func playAll(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	if msg := reflect.ValueOf(cmd()); msg.Kind() == reflect.Slice {
		for i := range msg.Len() {
			playAll(msg.Index(i).Interface().(tea.Cmd))
		}
	}
}

func TestSetupSoundsAndTheirSwitch(t *testing.T) {
	var played []string
	m := newSetup([]SetupRow{{Name: "Claude Code", Website: "code.claude.com"}}, nil)
	m.soundOn, m.sound = true, fakeSound{&played}

	for _, k := range []tea.KeyMsg{down, {Type: tea.KeyUp}, right} {
		next, cmd := m.Update(k)
		m = next.(setupModel)
		playAll(cmd)
	}
	if strings.Join(played, " ") != "click click" || m.soundOn {
		t.Fatalf("played %v, sound on %v; want a click for each move and Right turning sound off silently", played, m.soundOn)
	}
	if !strings.Contains(plain(m.View()), "Sound            off") {
		t.Errorf("the sound line must say off:\n%s", plain(m.View()))
	}
	next, cmd := m.Update(enter)
	m = next.(setupModel)
	playAll(cmd)
	if !m.soundOn || played[len(played)-1] != "confirm" {
		t.Errorf("Enter must turn sound back on and confirm; played %v", played)
	}
}

func TestSetupFitsASmallTerminalAndFollowsTheCursor(t *testing.T) {
	next, _ := newModel().Update(tea.WindowSizeMsg{Width: 50, Height: 9})
	m := next.(setupModel)
	for range 6 {
		view := m.View()
		if w, h := lipgloss.Width(view), lipgloss.Height(view); w > 50 || h > 9 {
			t.Fatalf("in a 50x9 window config is %dx%d:\n%s", w, h, plain(view))
		}
		if !strings.Contains(plain(view), "> ") {
			t.Fatalf("the chosen line must stay on screen:\n%s", plain(view))
		}
		m = press(m, tea.KeyMsg{Type: tea.KeyDown})
	}
}

func TestSetupShowsTheNoteOfAnAI(t *testing.T) {
	m := newSetup([]SetupRow{{ID: "codex", Name: "Codex CLI", Note: "needs an up to date Windows", State: core.ProviderState{Status: core.StatusReady}}}, nil)
	if view := plain(m.View()); !strings.Contains(view, "needs an up to date Windows") {
		t.Errorf("the note is missing:\n%s", view)
	}
}
