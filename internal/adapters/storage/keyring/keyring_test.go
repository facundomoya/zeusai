package keyring

import (
	"errors"
	"testing"

	gokeyring "github.com/zalando/go-keyring"

	"zeusai/internal/core"
)

func TestGetAndSet(t *testing.T) {
	gokeyring.MockInit() // in-memory keyring: tests never touch the real one
	var s Store

	if _, err := s.Get("GEMINI_API_KEY"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("missing secret: got %v, want ErrNotFound", err)
	}
	if err := s.Set("GEMINI_API_KEY", "test-value"); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get("GEMINI_API_KEY")
	if err != nil {
		t.Fatal(err)
	}
	if got != "test-value" {
		t.Errorf("Get = %q, want %q", got, "test-value")
	}
}
