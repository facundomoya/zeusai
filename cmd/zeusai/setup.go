package main

import (
	"context"

	"zeusai/internal/catalog"
	"zeusai/internal/core"
	"zeusai/internal/detector"
	"zeusai/internal/ports"
	"zeusai/internal/router"
	"zeusai/internal/ui"
)

// runSetup shows the setup screen and saves the user's choices. It reports
// whether the user asked to search for AIs again instead.
// results and providers are in the same order, as the detector returns them.
func runSetup(ctx context.Context, cfg core.Config, providers []ports.Provider, results []detector.Result,
	configs ports.ConfigStore, states ports.UsageStore) (core.Config, bool, error) {
	models, err := allModels(providers, results)
	if err != nil {
		return cfg, false, err
	}
	res, err := ui.RunSetup(setupRows(cfg, providers, results), taskRows(cfg, providers, results, models))
	if err != nil || !res.Saved {
		return cfg, res.SearchAgain, err
	}
	ready, tasks := res.Ready, res.Tasks

	if cfg.Providers == nil {
		cfg.Providers = map[string]core.ProviderConfig{}
	}
	for _, r := range ready { // AIs that are not ready are not a choice yet
		cfg.Providers[r.ID] = core.ProviderConfig{Enabled: r.Enabled, Access: r.Access}
		st := r.State
		st.Access = r.Access
		if err := states.SetState(ctx, st); err != nil {
			return cfg, false, err
		}
	}
	cfg.Tasks = map[core.TaskType]core.Assignment{}
	for _, t := range tasks {
		if t.Current >= 0 {
			c := t.Choices[t.Current]
			cfg.Tasks[t.Type] = core.Assignment{Provider: c.ProviderID, Model: c.ModelID}
		}
	}
	return cfg, false, configs.Save(cfg)
}

// setupRows lists every AI with what the user chose for it before.
func setupRows(cfg core.Config, providers []ports.Provider, results []detector.Result) []ui.SetupRow {
	rows := make([]ui.SetupRow, len(providers))
	for i, p := range providers {
		ready := results[i].State.Status == core.StatusReady
		row := ui.SetupRow{
			ID: p.ID(), Name: p.Name(), Website: p.Website(), State: results[i].State,
			Access:  p.DefaultAccess(),
			Enabled: ready && p.DefaultAccess() != core.AccessPayPerUse, // pay-per-use starts disabled
		}
		if pc, known := cfg.Providers[p.ID()]; known {
			row.Enabled, row.Access = pc.Enabled, pc.Access
		}
		rows[i] = row
	}
	return rows
}

// taskRows lists, for each kind of task, every ready AI and model ranked best
// first, with the one chosen before as current. With none chosen, the setup
// screen picks the best one that is on.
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
