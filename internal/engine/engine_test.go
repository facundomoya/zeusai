package engine

import (
	"context"
	"errors"
	"io"
	"testing"

	"zeusai/internal/core"
)

type fakeMemory struct{ events []core.Event }

func (f *fakeMemory) ProjectID(context.Context, string) (int64, error) { return 7, nil }
func (f *fakeMemory) AddEvent(_ context.Context, e core.Event) (int64, error) {
	f.events = append(f.events, e)
	return int64(len(f.events)), nil
}
func (f *fakeMemory) AddMemory(context.Context, core.Memory) error { return nil }
func (f *fakeMemory) Search(context.Context, int64, string, int) ([]core.Memory, error) {
	return nil, nil
}

type fakeProvider struct{ err error }

func (fakeProvider) ID() string                 { return "fake" }
func (fakeProvider) Name() string               { return "Fake" }
func (fakeProvider) Hint() string               { return "" }
func (fakeProvider) DefaultAccess() core.Access { return core.AccessUnknown }
func (fakeProvider) Detect(context.Context) (string, error) {
	return "", nil
}
func (f fakeProvider) Run(context.Context, string, io.Writer) error { return f.err }

func TestRunRecordsEveryOutcome(t *testing.T) {
	failure := errors.New("tool failed")
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	tests := []struct {
		name string
		ctx  context.Context
		err  error
		want core.Outcome
	}{
		{"success", context.Background(), nil, core.OutcomeOK},
		{"failure", context.Background(), failure, core.OutcomeFailed},
		{"cancelled", cancelled, context.Canceled, core.OutcomeCancelled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			memory := &fakeMemory{}
			p := fakeProvider{err: tt.err}

			err := New(memory).Run(tt.ctx, "C:/project", "fix the bug", p, p, io.Discard)
			if !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
			if len(memory.events) != 1 {
				t.Fatalf("recorded %d events, want 1", len(memory.events))
			}
			e := memory.events[0]
			if e.Outcome != tt.want || e.ProjectID != 7 || e.Provider != "fake" || e.Prompt != "fix the bug" {
				t.Errorf("event = %+v", e)
			}
		})
	}
}
