// Package catalog lists the models Zeus can pick and how good, fast and costly each one is.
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

// Model is one model of one provider.
type Model struct {
	Provider string                `yaml:"provider"`
	ID       string                `yaml:"id"` // value for the tool's model flag; empty means its default
	Name     string                `yaml:"name"`
	Speed    int                   `yaml:"speed"`
	Cost     int                   `yaml:"cost"`
	Quality  map[core.TaskType]int `yaml:"quality"`
}

// QualityFor rates the model for a task type, falling back to its default rating.
func (m Model) QualityFor(t core.TaskType) int {
	if q, ok := m.Quality[t]; ok {
		return q
	}
	return m.Quality["default"]
}

// Models returns every model in the catalog.
func Models() ([]Model, error) {
	var models []Model
	if err := yaml.Unmarshal(modelsYAML, &models); err != nil {
		return nil, fmt.Errorf("read model catalog: %w", err)
	}
	return models, nil
}

// WithListed replaces the provider's rating template, its entry with no id,
// with one model per listed id: the catalog's own entry when it has one,
// otherwise a copy of the template.
func WithListed(models []Model, provider string, ids []string) []Model {
	var template Model
	var out []Model
	for _, m := range models {
		if m.Provider == provider && m.ID == "" {
			template = m
		} else {
			out = append(out, m)
		}
	}
	for _, id := range ids {
		if !slices.ContainsFunc(out, func(m Model) bool { return m.Provider == provider && m.ID == id }) {
			m := template
			m.ID, m.Name = id, path.Base(id) // "opencode/glm-5" shows as "glm-5"
			out = append(out, m)
		}
	}
	return out
}
