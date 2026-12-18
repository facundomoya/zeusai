package router

import (
	"slices"

	"zeusai/internal/catalog"
	"zeusai/internal/core"
	"zeusai/internal/ports"
)

type Candidate struct {
	Provider ports.Provider
	Runner   ports.Runner
	Model    catalog.Model
}

type Option struct {
	Candidate
	Score float64
}

func (c Candidate) Matches(a core.Assignment) bool {
	return c.Provider.ID() == a.Provider && c.Model.ID == a.Model
}

const (
	qualityWeight = 2
	savingWeight  = 1
	speedWeight   = 0.5
)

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
