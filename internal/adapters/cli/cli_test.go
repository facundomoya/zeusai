package cli

import (
	"context"
	"errors"
	"strings"
	"testing"

	"zeusai/internal/core"
)

// The tests use the go command, which is always present where tests run.
func TestVersion(t *testing.T) {
	tests := []struct {
		name     string
		program  string
		args     []string
		wantErr  error
		contains string
	}{
		{"working program", "go", []string{"version"}, nil, "go version"},
		{"missing program", "zeusai-missing-program", nil, core.ErrNotFound, ""},
		{"program that fails", "go", []string{"-no-such-flag"}, core.ErrNotFound, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Version(context.Background(), tt.program, tt.args...)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if !strings.Contains(got, tt.contains) {
				t.Errorf("version = %q, want it to contain %q", got, tt.contains)
			}
		})
	}
}
