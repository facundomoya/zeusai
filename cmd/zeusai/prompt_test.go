package main

import (
	"context"
	"io"
	"strings"
	"testing"

	"zeusai/internal/core"
	"zeusai/internal/detector"
	"zeusai/internal/ports"
)

// fakeProvider is a provider; fakeRunner can also run prompts.
type fakeProvider struct{ id string }

func (f fakeProvider) ID() string                 { return f.id }
func (f fakeProvider) Name() string               { return "Fake " + f.id }
func (f fakeProvider) Hint() string               { return "" }
func (f fakeProvider) DefaultAccess() core.Access { return core.AccessUnknown }
func (f fakeProvider) Detect(context.Context) (string, error) {
	return "", nil
}

type fakeRunner struct {
	fakeProvider
	prompts *[]string
}

func (f fakeRunner) Run(_ context.Context, prompt string, out io.Writer) error {
	*f.prompts = append(*f.prompts, prompt)
	_, err := io.WriteString(out, "answer to "+prompt)
	return err
}

func TestPickRunner(t *testing.T) {
	providers := []ports.Provider{
		fakeRunner{fakeProvider: fakeProvider{"disabled"}},
		fakeRunner{fakeProvider: fakeProvider{"signed-out"}},
		fakeProvider{"cannot-run"},
		fakeRunner{fakeProvider: fakeProvider{"good"}},
	}
	ready := core.ProviderState{Status: core.StatusReady}
	results := []detector.Result{
		{State: ready},
		{State: core.ProviderState{Status: core.StatusNotSignedIn}},
		{State: ready},
		{State: ready},
	}
	cfg := core.Config{Providers: map[string]core.ProviderConfig{
		"disabled":   {Enabled: false},
		"signed-out": {Enabled: true},
		"cannot-run": {Enabled: true},
		"good":       {Enabled: true},
	}}

	p, _, ok := pickRunner(cfg, providers, results)
	if !ok || p.ID() != "good" {
		t.Fatalf("picked %v, %v; want good", p, ok)
	}

	cfg.Providers["good"] = core.ProviderConfig{Enabled: false}
	if _, _, ok := pickRunner(cfg, providers, results); ok {
		t.Error("picked a provider when none is usable")
	}
}

func TestPromptLoop(t *testing.T) {
	var prompts []string
	runner := fakeRunner{fakeProvider: fakeProvider{"good"}, prompts: &prompts}
	in := strings.NewReader("fix the bug\n\n  add tests  \nexit\nnot run\n")
	var out strings.Builder

	promptLoop(context.Background(), in, &out, runner, runner.Run)

	if strings.Join(prompts, "|") != "fix the bug|add tests" {
		t.Errorf("prompts = %q", prompts)
	}
	if !strings.Contains(out.String(), "Fake good  model: default") {
		t.Errorf("output does not name the AI and model: %q", out.String())
	}
	if !strings.Contains(out.String(), "answer to fix the bug") {
		t.Errorf("output is missing the answer: %q", out.String())
	}
}
