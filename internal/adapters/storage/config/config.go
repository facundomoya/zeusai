package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"

	"zeusai/internal/core"
	"zeusai/internal/ports"
)

var _ ports.ConfigStore = (*Store)(nil)

type Store struct {
	path string
}

var renamedSteps = map[core.TaskType]core.TaskType{
	"architecture": core.TaskUnderstand,
	"implement":    core.TaskBuild,
	"tests":        core.TaskVerify,
	"explain":      core.TaskClose,
}

func New(path string) *Store {
	return &Store{path: path}
}

func (s *Store) Load() (core.Config, error) {
	var cfg core.Config
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, fmt.Errorf("config %s: %w", s.path, core.ErrNotFound)
	}
	if err != nil {
		return cfg, fmt.Errorf("read config: %w", err)
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("parse config: %w", err)
	}
	for old, step := range renamedSteps {
		if a, ok := cfg.Tasks[old]; ok {
			delete(cfg.Tasks, old)
			if _, set := cfg.Tasks[step]; !set {
				cfg.Tasks[step] = a
			}
		}
	}
	return cfg, nil
}

func (s *Store) Save(cfg core.Config) error {
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return fmt.Errorf("create config folder: %w", err)
	}
	if err := os.WriteFile(s.path, data, 0o600); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	return nil
}
