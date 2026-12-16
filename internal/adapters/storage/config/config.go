// Package config reads and writes the generated config.yaml.
// It implements ports.ConfigStore.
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

// Store is the YAML config adapter.
type Store struct {
	path string
}

// New returns a store for the config file at path.
func New(path string) *Store {
	return &Store{path: path}
}

// Load reads the config. It returns core.ErrNotFound if the file does not exist yet.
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
	return cfg, nil
}

// Save writes the config, creating its folder if needed.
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
