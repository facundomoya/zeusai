package main

import (
	"context"
	"io"
	"testing"

	"zeusai/internal/catalog"
	"zeusai/internal/core"
	"zeusai/internal/detector"
	"zeusai/internal/ports"
)

// fakeProvider is a provider; fakeRunner can also run prompts.
type fakeProvider struct{ id string }

func (f fakeProvider) ID() string                 { return f.id }
func (f fakeProvider) Name() string               { return "Fake " + f.id }
func (f fakeProvider) Website() string            { return "" }
func (f fakeProvider) DefaultAccess() core.Access { return core.AccessUnknown }
func (f fakeProvider) Detect(context.Context) (string, error) {
	return "", nil
}

type fakeRunner struct{ fakeProvider }

func (fakeRunner) Run(context.Context, string, string, io.Writer) (core.Usage, error) {
	return core.Usage{}, nil
}

func TestCandidates(t *testing.T) {
	providers := []ports.Provider{
		fakeRunner{fakeProvider{"disabled"}},
		fakeRunner{fakeProvider{"signed-out"}},
		fakeProvider{"cannot-run"},
		fakeRunner{fakeProvider{"good"}},
	}
	ready := detector.Result{State: core.ProviderState{Status: core.StatusReady}}
	results := []detector.Result{ready, {State: core.ProviderState{Status: core.StatusNotSignedIn}}, ready, ready}
	cfg := core.Config{Providers: map[string]core.ProviderConfig{
		"disabled": {Enabled: false}, "signed-out": {Enabled: true}, "cannot-run": {Enabled: true}, "good": {Enabled: true},
	}}
	var models []catalog.Model
	for _, id := range []string{"disabled", "signed-out", "cannot-run", "good", "good"} {
		models = append(models, catalog.Model{Provider: id, Name: id})
	}

	list := candidates(providers, results, models, func(id string) bool { return cfg.Providers[id].Enabled })

	if len(list) != 2 || list[0].Provider.ID() != "good" || list[1].Provider.ID() != "good" {
		t.Errorf("candidates = %+v, want the two models of good", list)
	}
}

func TestAllModelsUsesListedModels(t *testing.T) {
	providers := []ports.Provider{fakeProvider{"opencode"}, fakeProvider{"claude"}}
	results := []detector.Result{{Models: []string{"opencode/big-pickle"}}, {}}

	models, err := allModels(providers, results)
	if err != nil {
		t.Fatal(err)
	}

	var opencode []string
	for _, m := range models {
		if m.Provider == "opencode" {
			opencode = append(opencode, m.ID)
		}
	}
	if len(opencode) != 1 || opencode[0] != "opencode/big-pickle" {
		t.Errorf("opencode models = %v, want only the listed one", opencode)
	}
}
