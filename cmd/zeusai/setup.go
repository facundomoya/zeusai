package main

import (
	"context"

	"zeusai/internal/adapters/sound"
	"zeusai/internal/catalog"
	"zeusai/internal/core"
	"zeusai/internal/detector"
	"zeusai/internal/ports"
	"zeusai/internal/router"
	"zeusai/internal/ui"
)

func runSetup(ctx context.Context, cfg core.Config, providers []ports.Provider, results []detector.Result, models []catalog.Model,
	configs ports.ConfigStore, states ports.UsageStore) (core.Config, bool, error) {
	res, err := ui.RunSetup(setupRows(cfg, providers, results), taskRows(cfg, providers, results, models), !cfg.SoundOff, sound.Player{})
	if err != nil || !res.Saved {
		return cfg, res.SearchAgain, err
	}
	ready, tasks := res.Ready, res.Tasks

	if cfg.Providers == nil {
		cfg.Providers = map[string]core.ProviderConfig{}
	}
	for _, r := range ready {
		cfg.Providers[r.ID] = core.ProviderConfig{Enabled: r.Enabled, Access: r.Access}
		st := r.State
		st.Access = r.Access
		if err := states.SetState(ctx, st); err != nil {
			return cfg, false, err
		}
	}
	cfg.SoundOff = !res.Sound
	cfg.Tasks = map[core.TaskType]core.Assignment{}
	for _, t := range tasks {
		if t.Current >= 0 {
			c := t.Choices[t.Current]
			cfg.Tasks[t.Type] = core.Assignment{Provider: c.ProviderID, Model: c.ModelID}
		}
	}
	return cfg, false, configs.Save(cfg)
}

func setupRows(cfg core.Config, providers []ports.Provider, results []detector.Result) []ui.SetupRow {
	rows := make([]ui.SetupRow, len(providers))
	for i, p := range providers {
		ready := results[i].State.Status == core.StatusReady
		row := ui.SetupRow{
			ID: p.ID(), Name: p.Name(), Website: p.Website(), State: results[i].State,
			Access:  p.DefaultAccess(),
			Enabled: ready,
		}
		if n, ok := p.(ports.Noted); ok {
			row.Note = n.Note()
		}
		if pc, known := cfg.Providers[p.ID()]; known {
			row.Enabled, row.Access = pc.Enabled, pc.Access
		}
		rows[i] = row
	}
	return rows
}

func taskRows(cfg core.Config, providers []ports.Provider, results []detector.Result, models []catalog.Model) []ui.TaskRow {
	all := candidates(providers, results, models, func(string) bool { return true })
	rows := make([]ui.TaskRow, len(core.TaskTypes))
	for i, task := range core.TaskTypes {
		row := ui.TaskRow{Type: task, Current: -1}
		for j, o := range router.Rank(task, all) {
			row.Choices = append(row.Choices, ui.TaskChoice{
				ProviderID: o.Provider.ID(), ModelID: o.Model.ID, Model: o.Model.Name,
			})
			if assigned, ok := cfg.Tasks[task]; ok && o.Matches(assigned) {
				row.Current = j
			}
		}
		rows[i] = row
	}
	return rows
}
