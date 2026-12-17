package detector

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"zeusai/internal/core"
	"zeusai/internal/ports"
)

type fakeProvider struct {
	id      string
	version string
	err     error
}

func (f fakeProvider) ID() string                 { return f.id }
func (f fakeProvider) Name() string               { return "Fake " + f.id }
func (f fakeProvider) Website() string            { return "" }
func (f fakeProvider) DefaultAccess() core.Access { return core.AccessUnknown }
func (f fakeProvider) Detect(context.Context) (string, error) {
	return f.version, f.err
}

type fakeStore struct {
	mu     sync.Mutex
	states map[string]core.ProviderState
}

func (s *fakeStore) Record(context.Context, core.UsageRecord) error { return nil }

func (s *fakeStore) State(_ context.Context, id string) (core.ProviderState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.states[id]
	if !ok {
		return st, core.ErrNotFound
	}
	return st, nil
}

func (s *fakeStore) Totals(context.Context, time.Time) ([]core.UsageTotal, error) { return nil, nil }
func (s *fakeStore) SetWindows(context.Context, string, []core.PlanWindow) error  { return nil }
func (s *fakeStore) Windows(context.Context) ([]core.PlanWindow, error)           { return nil, nil }

func (s *fakeStore) SetState(_ context.Context, st core.ProviderState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.states[st.Provider] = st
	return nil
}

func TestScan(t *testing.T) {
	providers := []ports.Provider{
		fakeProvider{id: "ready", version: "1.0"},
		fakeProvider{id: "missing", err: fmt.Errorf("wrapped: %w", core.ErrNotFound)},
		fakeProvider{id: "signedout", version: "2.0", err: core.ErrNotSignedIn},
		fakeProvider{id: "badkey", err: core.ErrInvalidKey},
		fakeProvider{id: "broken", err: errors.New("boom")},
	}
	store := &fakeStore{states: map[string]core.ProviderState{
		"ready": {Provider: "ready", Status: core.StatusNotFound, Access: core.AccessSubscription, Plan: "pro"},
	}}

	results, err := New(providers, store).Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	want := []struct {
		id      string
		status  core.Status
		version string
		access  core.Access
	}{
		{"ready", core.StatusReady, "1.0", core.AccessSubscription},
		{"missing", core.StatusNotFound, "", core.AccessUnknown},
		{"signedout", core.StatusNotSignedIn, "2.0", core.AccessUnknown},
		{"badkey", core.StatusInvalidKey, "", core.AccessUnknown},
		{"broken", core.StatusError, "", core.AccessUnknown},
	}
	if len(results) != len(want) {
		t.Fatalf("got %d results, want %d", len(results), len(want))
	}
	for i, w := range want {
		got := results[i].State
		if got.Provider != w.id || got.Status != w.status || got.Version != w.version || got.Access != w.access {
			t.Errorf("result %d = %+v, want id=%s status=%s version=%q access=%s",
				i, got, w.id, w.status, w.version, w.access)
		}
		saved, err := store.State(context.Background(), w.id)
		if err != nil || saved.Status != w.status {
			t.Errorf("saved state for %s = %+v (err %v), want status %s", w.id, saved, err, w.status)
		}
	}
	if results[0].Name != "Fake ready" || results[0].State.Plan != "pro" {
		t.Errorf("first result = %+v, want name and plan kept", results[0])
	}
}

type fakeLister struct {
	fakeProvider
	models []string
}

func (f fakeLister) Models(context.Context) ([]string, error) { return f.models, nil }

func TestScanListsModels(t *testing.T) {
	providers := []ports.Provider{
		fakeLister{fakeProvider{id: "free", version: "1.0"}, []string{"opencode/big-pickle"}},
		fakeLister{fakeProvider{id: "empty", version: "1.0"}, nil},
	}
	results, err := New(providers, &fakeStore{states: map[string]core.ProviderState{}}).Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if results[0].State.Status != core.StatusReady || len(results[0].Models) != 1 {
		t.Errorf("free = %+v, want ready with its model", results[0])
	}
	if results[1].State.Status != core.StatusNotSignedIn {
		t.Errorf("empty = %s, want not signed in: with no models it cannot run tasks", results[1].State.Status)
	}
}

func TestScanKeepsALimitUntilItsReset(t *testing.T) {
	later, earlier := time.Now().Add(time.Hour).Truncate(time.Second), time.Now().Add(-time.Hour)
	store := &fakeStore{states: map[string]core.ProviderState{
		"limited": {Provider: "limited", Status: core.StatusLimitReached, ResetAt: later},
		"renewed": {Provider: "renewed", Status: core.StatusLimitReached, ResetAt: earlier},
	}}
	providers := []ports.Provider{fakeProvider{id: "limited"}, fakeProvider{id: "renewed"}}

	results, err := New(providers, store).Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if st := results[0].State; st.Status != core.StatusLimitReached || !st.ResetAt.Equal(later) {
		t.Errorf("limited = %+v, want the limit kept until its reset", st)
	}
	if results[1].State.Status != core.StatusReady {
		t.Errorf("renewed = %s, want ready once the reset time passed", results[1].State.Status)
	}
}
