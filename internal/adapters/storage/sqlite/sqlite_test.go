package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"zeusai/internal/core"
)

func openTest(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestOpenTwiceKeepsSchemaVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	for i := 0; i < 2; i++ {
		s, err := Open(path)
		if err != nil {
			t.Fatalf("open #%d: %v", i+1, err)
		}
		var version int
		if err := s.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
			t.Fatalf("read version: %v", err)
		}
		if version != 4 {
			t.Errorf("open #%d: schema version = %d, want 4", i+1, version)
		}
		s.Close()
	}
}

func TestProjectIDIsStable(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()

	first, err := s.ProjectID(ctx, `C:\work\app`)
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.ProjectID(ctx, `C:\work\app`)
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.ProjectID(ctx, `C:\work\api`)
	if err != nil {
		t.Fatal(err)
	}
	if first != again {
		t.Errorf("same path gave ids %d and %d", first, again)
	}
	if first == other {
		t.Errorf("different paths gave the same id %d", first)
	}
}

func TestSearch(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()

	project, err := s.ProjectID(ctx, `C:\work\app`)
	if err != nil {
		t.Fatal(err)
	}
	otherProject, err := s.ProjectID(ctx, `C:\work\api`)
	if err != nil {
		t.Fatal(err)
	}
	eventID, err := s.AddEvent(ctx, core.Event{
		ProjectID: project, CreatedAt: time.Now(), Prompt: "fix login",
		TaskType: "debug", Provider: "claude", Model: "sonnet", Outcome: core.OutcomeOK,
		Usage: core.Usage{InputTokens: 1200, OutputTokens: 80, PremiumRequests: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	var in, out, premium int
	if err := s.db.QueryRow("SELECT input_tokens, output_tokens, premium_requests FROM events WHERE id = ?", eventID).Scan(&in, &out, &premium); err != nil {
		t.Fatal(err)
	}
	if in != 1200 || out != 80 || premium != 1 {
		t.Errorf("saved usage = %d, %d, %d; want 1200, 80, 1", in, out, premium)
	}
	memories := []core.Memory{
		{ProjectID: project, Kind: core.MemorySummary, Content: "Fixed the login middleware in auth.go", EventID: eventID},
		{ProjectID: project, Kind: core.MemoryConvention, Content: "Validate input with Zod"},
		{ProjectID: otherProject, Kind: core.MemoryNote, Content: "The login page lives elsewhere"},
	}
	for _, m := range memories {
		m.CreatedAt = time.Now()
		if err := s.AddMemory(ctx, m); err != nil {
			t.Fatal(err)
		}
	}

	tests := []struct {
		name  string
		query string
		want  int
	}{
		{"matches one word", "login", 1},
		{"matches any word", "login zod", 2},
		{"no match", "payments", 0},
		{"empty query", "   ", 0},
		{"stray quotes are ignored", `"login`, 1},
		{"punctuation and short words are ignored", "fix the login? - a", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := s.Search(ctx, project, tt.query, 10)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != tt.want {
				t.Errorf("Search(%q) returned %d memories, want %d", tt.query, len(got), tt.want)
			}
		})
	}

	notes, err := s.Memories(ctx, project, core.MemoryConvention, 10)
	if err != nil || len(notes) != 1 || notes[0].Content != "Validate input with Zod" {
		t.Errorf("conventions = %+v, err %v", notes, err)
	}
	all, err := s.Memories(ctx, project, "", 10)
	if err != nil || len(all) != 2 || all[0].Kind != core.MemoryConvention {
		t.Errorf("all = %+v, err %v; want both, newest first", all, err)
	}
	if err := s.Forget(ctx, project); err != nil {
		t.Fatal(err)
	}
	left, _ := s.Memories(ctx, project, "", 10)
	found, _ := s.Search(ctx, project, "login", 10)
	other, _ := s.Memories(ctx, otherProject, "", 10)
	if len(left) != 0 || len(found) != 0 || len(other) != 1 {
		t.Errorf("after forget: %d left, %d found, %d in the other project; want 0, 0, 1", len(left), len(found), len(other))
	}
}

func TestProviderState(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()

	if _, err := s.State(ctx, "claude"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("missing state: got %v, want ErrNotFound", err)
	}

	reset := time.Date(2026, 12, 15, 18, 40, 0, 0, time.UTC)
	want := core.ProviderState{
		Provider: "claude", Status: core.StatusLimitReached, Access: core.AccessSubscription,
		Plan: "pro", Version: "2.0.0", ResetAt: reset, CheckedAt: reset.Add(-time.Hour),
	}
	if err := s.SetState(ctx, want); err != nil {
		t.Fatal(err)
	}
	want.Status = core.StatusReady
	want.ResetAt = time.Time{}
	if err := s.SetState(ctx, want); err != nil {
		t.Fatal(err)
	}

	got, err := s.State(ctx, "claude")
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("State = %+v, want %+v", got, want)
	}
}

func TestRecordUsage(t *testing.T) {
	s := openTest(t)
	err := s.Record(context.Background(), core.UsageRecord{
		CreatedAt: time.Now(), Provider: "copilot", Model: "gpt-5",
		Outcome: core.OutcomeOK, Duration: 3 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestTotalsAndWindows(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	project, err := s.ProjectID(ctx, `C:\work\shop`)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, e := range []core.Event{
		{Provider: "claude", CreatedAt: now, Usage: core.Usage{InputTokens: 100, OutputTokens: 10}},
		{Provider: "claude", CreatedAt: now, Usage: core.Usage{InputTokens: 50, OutputTokens: 5}},
		{Provider: "copilot", CreatedAt: now, Usage: core.Usage{OutputTokens: 7, PremiumRequests: 1}},
		{Provider: "claude", CreatedAt: now.Add(-48 * time.Hour), Usage: core.Usage{InputTokens: 999}},
	} {
		e.ProjectID, e.Outcome = project, core.OutcomeOK
		if _, err := s.AddEvent(ctx, e); err != nil {
			t.Fatal(err)
		}
	}

	totals, err := s.Totals(ctx, now.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	want := []core.UsageTotal{
		{Provider: "claude", Tasks: 2, InputTokens: 150, OutputTokens: 15},
		{Provider: "copilot", Tasks: 1, OutputTokens: 7, PremiumRequests: 1},
	}
	if len(totals) != 2 || totals[0] != want[0] || totals[1] != want[1] {
		t.Errorf("totals = %+v, want %+v", totals, want)
	}

	resetAt := now.Add(time.Hour).Truncate(time.Second)
	if err := s.SetWindows(ctx, "claude", []core.PlanWindow{{Name: "5-hour", Used: 0.5, ResetAt: resetAt}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetWindows(ctx, "claude", []core.PlanWindow{{Name: "5-hour", Used: 0.66, ResetAt: resetAt}}); err != nil {
		t.Fatal(err)
	}
	windows, err := s.Windows(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(windows) != 1 || windows[0].Provider != "claude" || windows[0].Used != 0.66 || !windows[0].ResetAt.Equal(resetAt) {
		t.Errorf("windows = %+v, want only the latest", windows)
	}
}

func TestCommitChoiceIsSavedPerProject(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	shop, _ := s.ProjectID(ctx, `C:\shop`)
	blog, _ := s.ProjectID(ctx, `C:\blog`)
	if known, _, err := s.Commits(ctx, shop); err != nil || known {
		t.Fatalf("a new project has no choice yet, got known %v err %v", known, err)
	}
	if err := s.SetCommits(ctx, shop, true); err != nil {
		t.Fatal(err)
	}
	if known, on, _ := s.Commits(ctx, shop); !known || !on {
		t.Error("shop must say yes")
	}
	if known, _, _ := s.Commits(ctx, blog); known {
		t.Error("blog must still have no choice")
	}
}
