package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"zeusai/internal/core"
)

func TestLoadMissingFile(t *testing.T) {
	s := New(filepath.Join(t.TempDir(), "config.yaml"))
	if _, err := s.Load(); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestSaveAndLoad(t *testing.T) {
	s := New(filepath.Join(t.TempDir(), "nested", "config.yaml"))
	want := core.DefaultConfig()
	want.Providers = map[string]core.ProviderConfig{
		"claude":   {Enabled: true, Access: core.AccessSubscription, Plan: "pro"},
		"opencode": {Enabled: true, Access: core.AccessFree},
	}

	if err := s.Save(want); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Load = %+v, want %+v", got, want)
	}
}

func TestLoadRenamesTheOldSteps(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	old := "tasks:\n  architecture: {provider: claude, model: opus}\n  implement: {provider: copilot}\n  tests: {provider: opencode}\n  explain: {provider: claude, model: haiku}\n"
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := New(path).Load()
	if err != nil {
		t.Fatal(err)
	}
	want := map[core.TaskType]core.Assignment{
		core.TaskUnderstand: {Provider: "claude", Model: "opus"},
		core.TaskBuild:      {Provider: "copilot"},
		core.TaskVerify:     {Provider: "opencode"},
		core.TaskClose:      {Provider: "claude", Model: "haiku"},
	}
	if !reflect.DeepEqual(cfg.Tasks, want) {
		t.Errorf("tasks = %+v, want %+v", cfg.Tasks, want)
	}
}
