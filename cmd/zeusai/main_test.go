package main

import (
	"testing"

	"zeusai/internal/core"
	"zeusai/internal/detector"
	"zeusai/internal/ports"
)

func TestConfigured(t *testing.T) {
	off := core.Config{Providers: map[string]core.ProviderConfig{"claude": {Enabled: false}}}
	on := core.Config{Providers: map[string]core.ProviderConfig{"claude": {Enabled: false}, "codex": {Enabled: true}}}

	if configured(core.Config{}) || configured(off) || !configured(on) {
		t.Error("init must open only after config was saved with an AI turned on")
	}
}

func TestProviderRowsShowTurnedOffAIsAsDisabled(t *testing.T) {
	providers := []ports.Provider{fakeProvider{"claude"}, fakeProvider{"codex"}}
	ready := detector.Result{Name: "AI", State: core.ProviderState{Status: core.StatusReady}}
	cfg := core.Config{Providers: map[string]core.ProviderConfig{"claude": {Enabled: false}}}

	rows := providerRows(cfg, providers, []detector.Result{ready, ready})

	if rows[0].State.Status != core.StatusDisabled || rows[1].State.Status != core.StatusReady {
		t.Errorf("statuses = %s, %s; want disabled, ready", rows[0].State.Status, rows[1].State.Status)
	}
}
