package main

import (
	"zeusai/internal/catalog"
	"zeusai/internal/core"
	"zeusai/internal/detector"
	"zeusai/internal/ports"
	"zeusai/internal/router"
)

// candidates returns a candidate for each catalog model of every ready
// provider that can run prompts and that on accepts.
// results and providers are in the same order, as the detector returns them.
func candidates(providers []ports.Provider, results []detector.Result, models []catalog.Model, on func(id string) bool) []router.Candidate {
	var list []router.Candidate
	for i, p := range providers {
		runner, ok := p.(ports.Runner)
		if !ok || !on(p.ID()) || results[i].State.Status != core.StatusReady {
			continue
		}
		for _, m := range models {
			if m.Provider == p.ID() {
				list = append(list, router.Candidate{Provider: p, Runner: runner, Model: m})
			}
		}
	}
	return list
}

// allModels returns the catalog, with the models each provider listed in
// place of its rating template.
func allModels(providers []ports.Provider, results []detector.Result) ([]catalog.Model, error) {
	models, err := catalog.Models()
	if err != nil {
		return nil, err
	}
	for i, r := range results {
		if r.Models != nil {
			models = catalog.WithListed(models, providers[i].ID(), r.Models)
		}
	}
	return models, nil
}
