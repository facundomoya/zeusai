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
		if version != 2 {
			t.Errorf("open #%d: schema version = %d, want 2", i+1, version)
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
