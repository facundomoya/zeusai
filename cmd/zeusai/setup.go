package main

import (
	"context"
	"os"

	"github.com/charmbracelet/x/term"

	"zeusai/internal/core"
	"zeusai/internal/detector"
	"zeusai/internal/ports"
	"zeusai/internal/ui"
)

// needsSetup reports whether detection found a provider the user has not chosen about yet.
func needsSetup(cfg core.Config, providers []ports.Provider) bool {
	for _, p := range providers {
		if _, known := cfg.Providers[p.ID()]; !known {
			return true
		}
	}
	return false
}

// isTerminal reports whether Zeus runs in an interactive console.
// A plain file-mode check is not enough: on Windows the null device looks like a console.
func isTerminal() bool {
	return term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd())
}

// runSetup shows the setup screen and saves the user's choices.
// results and providers are in the same order, as the detector returns them.
func runSetup(ctx context.Context, cfg core.Config, providers []ports.Provider, results []detector.Result,
	configs ports.ConfigStore, states ports.UsageStore) (core.Config, error) {
	rows := make([]ui.SetupRow, len(providers))
	for i, p := range providers {
		ready := results[i].State.Status == core.StatusReady
		row := ui.SetupRow{
			ID: p.ID(), Name: p.Name(), Hint: p.Hint(), State: results[i].State,
			Access:  p.DefaultAccess(),
			Enabled: ready && p.DefaultAccess() != core.AccessPayPerUse, // pay-per-use starts disabled
		}
		if pc, known := cfg.Providers[p.ID()]; known {
			row.Enabled, row.Access = pc.Enabled, pc.Access
		}
		rows[i] = row
	}

	rows, saved, err := ui.RunSetup(rows)
	if err != nil || !saved {
		return cfg, err
	}

	if cfg.Providers == nil {
		cfg.Providers = map[string]core.ProviderConfig{}
	}
	for _, r := range rows {
		cfg.Providers[r.ID] = core.ProviderConfig{Enabled: r.Enabled, Access: r.Access}
		st := r.State
		st.Access = r.Access
		if err := states.SetState(ctx, st); err != nil {
			return cfg, err
		}
	}
	return cfg, configs.Save(cfg)
}
