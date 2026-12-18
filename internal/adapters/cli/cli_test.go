package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"strings"
	"testing"

	"zeusai/internal/core"
)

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

func TestStream(t *testing.T) {
	var out strings.Builder
	if err := Stream(context.Background(), &out, "go", "version"); err != nil {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(out.String(), "go version") {
		t.Errorf("output = %q, want it to contain the go version", out.String())
	}

	err := Stream(context.Background(), &out, "zeusai-missing-program")
	if !errors.Is(err, core.ErrNotFound) {
		t.Errorf("missing program: err = %v, want %v", err, core.ErrNotFound)
	}

	var exit *exec.ExitError
	if err := Stream(context.Background(), &out, "go", "-no-such-flag"); !errors.As(err, &exit) {
		t.Errorf("failing program: err = %v, want an exit error", err)
	}
}

func TestJSONLines(t *testing.T) {
	var out strings.Builder
	var events []string
	err := JSONLines(context.Background(), &out, "", nil, func(e []byte) { events = append(events, string(e)) },
		"go", "env", "-json", "GOOS")

	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 || !strings.Contains(out.String(), "GOOS") {
		t.Errorf("events %q, out %q: a multi-line object is not one event per line, so it goes to out", events, out.String())
	}
}

func TestJSONLinesSendsTheInput(t *testing.T) {
	var events []string
	input := "first line\nsecond \"line\" & more"
	err := JSONLines(context.Background(), io.Discard, input, nil, func(e []byte) { events = append(events, string(e)) },
		"go", "run", "testdata/echo.go")
	if err != nil {
		t.Fatal(err)
	}
	want, _ := json.Marshal(input)
	if len(events) != 1 || events[0] != string(want) {
		t.Errorf("events = %q, want the whole input back", events)
	}
}

func TestJSONLinesAddsTheEnvironment(t *testing.T) {
	var events []string
	err := JSONLines(context.Background(), io.Discard, "", []string{"ZEUS_TEST_VALUE=on"}, func(e []byte) { events = append(events, string(e)) },
		"go", "run", "testdata/env.go")
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0] != `"on"` {
		t.Errorf("events = %q, want the added variable", events)
	}
}
