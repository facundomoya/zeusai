package engine

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"zeusai/internal/catalog"
	"zeusai/internal/core"
	"zeusai/internal/router"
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

type fakeProvider struct {
	err       error
	gotModel  *string
	gotPrompt *string
}

func (fakeProvider) ID() string                 { return "fake" }
func (fakeProvider) Name() string               { return "Fake" }
func (fakeProvider) Website() string            { return "" }
func (fakeProvider) DefaultAccess() core.Access { return core.AccessUnknown }
func (fakeProvider) Detect(context.Context) (string, error) {
	return "", nil
}
func (f fakeProvider) Run(_ context.Context, prompt, model string, _ io.Writer) (core.Usage, error) {
	*f.gotPrompt, *f.gotModel = prompt, model
	return core.Usage{InputTokens: 100, OutputTokens: 20}, f.err
}

func candidate(p fakeProvider, id string, quality int) router.Candidate {
	return router.Candidate{Provider: p, Runner: p, Model: catalog.Model{
		ID: id, Speed: 3, Cost: 3, Quality: map[core.TaskType]int{"default": quality},
	}}
}

func TestPlanRanksForTheTaskType(t *testing.T) {
	var prompt, model string
	p := fakeProvider{gotPrompt: &prompt, gotModel: &model}
	e := New(&fakeMemory{}, "C:/project",
		[]router.Candidate{candidate(p, "weak", 2), candidate(p, "strong", 5)}, nil)

	plan := e.Plan("fix the bug in the login")

	if plan.TaskType != core.TaskDebug {
		t.Errorf("task type = %s, want debug", plan.TaskType)
	}
	if plan.Options[0].Model.ID != "strong" {
		t.Errorf("best option = %s, want strong", plan.Options[0].Model.ID)
	}
}

func TestPlanPutsTheChosenAIFirst(t *testing.T) {
	var prompt, model string
	p := fakeProvider{gotPrompt: &prompt, gotModel: &model}
	e := New(&fakeMemory{}, "C:/project",
		[]router.Candidate{candidate(p, "weak", 2), candidate(p, "mid", 3), candidate(p, "strong", 5)},
		map[core.TaskType]core.Assignment{core.TaskDebug: {Provider: "fake", Model: "weak"}})

	options := e.Plan("fix the bug in the login").Options

	var got []string
	for _, o := range options {
		got = append(got, o.Model.ID)
	}
	if strings.Join(got, " ") != "weak strong mid" {
		t.Errorf("options = %v, want the chosen one first and the rest by rank", got)
	}
}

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
			var prompt, model string
			memory := &fakeMemory{}
			p := fakeProvider{err: tt.err, gotPrompt: &prompt, gotModel: &model}
			e := New(memory, "C:/project", []router.Candidate{candidate(p, "sonnet", 4)}, nil)
			plan := e.Plan("fix the bug")

			usage, err := e.Run(tt.ctx, plan, plan.Options[0], io.Discard)
			if !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
			if prompt != "fix the bug" || model != "sonnet" {
				t.Errorf("ran %q with model %q", prompt, model)
			}
			if len(memory.events) != 1 {
				t.Fatalf("recorded %d events, want 1", len(memory.events))
			}
			e0 := memory.events[0]
			if e0.Outcome != tt.want || e0.ProjectID != 7 || e0.Provider != "fake" || e0.Model != "sonnet" || e0.TaskType != "debug" {
				t.Errorf("event = %+v", e0)
			}
			if usage.OutputTokens != 20 || e0.Usage != usage {
				t.Errorf("usage = %+v, recorded %+v; want the runner's usage in both", usage, e0.Usage)
			}
		})
	}
}
