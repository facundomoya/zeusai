// Package router ranks the models the user can use for a task.
package router

import (
	"slices"

	"zeusai/internal/catalog"
	"zeusai/internal/core"
	"zeusai/internal/ports"
)

// Candidate is a model of a provider the user can run tasks with.
type Candidate struct {
	Provider ports.Provider
	Runner   ports.Runner
	Model    catalog.Model
}

// Option is a candidate with its score for one task; higher is better.
type Option struct {
	Candidate
	Score float64
}

// Matches reports whether the candidate is the AI and model of the assignment.
func (c Candidate) Matches(a core.Assignment) bool {
	return c.Provider.ID() == a.Provider && c.Model.ID == a.Model
}

// How much quality, saving and speed count. With the catalog's ratings this
// picks mid models for real work and small models for small tasks.
const (
	qualityWeight = 2
	savingWeight  = 1
	speedWeight   = 0.5
)

// Rank scores every candidate for the task and returns them best first.
// Ties keep the candidates' order.
func Rank(task core.TaskType, candidates []Candidate) []Option {
	options := make([]Option, len(candidates))
	for i, c := range candidates {
		m := c.Model
		score := float64(m.QualityFor(task))*qualityWeight + float64(6-m.Cost)*savingWeight + float64(m.Speed)*speedWeight
		options[i] = Option{Candidate: c, Score: score}
	}
	slices.SortStableFunc(options, func(a, b Option) int {
		switch {
		case a.Score > b.Score:
			return -1
		case a.Score < b.Score:
			return 1
		}
		return 0
	})
	return options
}
