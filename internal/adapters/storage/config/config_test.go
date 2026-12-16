package config

import (
	"errors"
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
		"claude": {Enabled: true, Access: core.AccessSubscription, Plan: "pro"},
		"gemini": {Enabled: true, Access: core.AccessFree, KeySource: "env:GEMINI_API_KEY"},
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
