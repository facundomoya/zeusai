package ui

import (
	"testing"

	"zeusai/internal/core"
)

func TestLoadingBar(t *testing.T) {
	tests := []struct {
		frame int
		want  string
	}{
		{0, "▰▰▰▱▱▱▱"},
		{1, "▱▰▰▰▱▱▱"},
		{4, "▱▱▱▱▰▰▰"},
		{5, "▱▱▱▰▰▰▱"},
	}
	for _, tt := range tests {
		if got := loadingBar(tt.frame); got != tt.want {
			t.Errorf("loadingBar(%d) = %q, want %q", tt.frame, got, tt.want)
		}
	}
}

func TestAnswerHeader(t *testing.T) {
	want := " Claude Code  model: Claude Sonnet  task: architecture"
	if got := AnswerHeader("Claude Code", "Claude Sonnet", core.TaskArchitecture); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
