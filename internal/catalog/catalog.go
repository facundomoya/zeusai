package catalog

import (
	_ "embed"
	"fmt"
	"path"
	"slices"

	"gopkg.in/yaml.v3"

	"zeusai/internal/core"
)

//go:embed models.yaml
var modelsYAML []byte

type Model struct {
	Provider string                `yaml:"provider"`
	ID       string                `yaml:"id"`
	Name     string                `yaml:"name"`
	Speed    int                   `yaml:"speed"`
	Cost     int                   `yaml:"cost"`
	Quality  map[core.TaskType]int `yaml:"quality"`
}

func (m Model) QualityFor(t core.TaskType) int {
	if q, ok := m.Quality[t]; ok {
		return q
	}
	return m.Quality["default"]
}

func Models() ([]Model, error) {
	var models []Model
	if err := yaml.Unmarshal(modelsYAML, &models); err != nil {
		return nil, fmt.Errorf("read model catalog: %w", err)
	}
	return models, nil
}

func WithListed(models []Model, provider string, ids []string) []Model {
	var template Model
	var out []Model
	for _, m := range models {
		switch {
		case m.Provider == provider && m.ID == "":
			template = m
		case m.Provider != provider || slices.Contains(ids, m.ID):
			out = append(out, m)
		}
	}
	for _, id := range ids {
		if !slices.ContainsFunc(out, func(m Model) bool { return m.Provider == provider && m.ID == id }) {
			m := template
			m.ID, m.Name = id, path.Base(id)
			out = append(out, m)
		}
	}
	return out
}
