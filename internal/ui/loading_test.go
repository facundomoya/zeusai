package ui

import (
	"testing"
	"time"

	"zeusai/internal/core"
)

func TestElapsed(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{1400 * time.Millisecond, "1s"},
		{59 * time.Second, "59s"},
		{119 * time.Second, "1min 59s"},
	}
	for _, tt := range tests {
		if got := elapsed(tt.d); got != tt.want {
			t.Errorf("elapsed(%v) = %q, want %q", tt.d, got, tt.want)
		}
	}
}

func TestSpinnerTurns(t *testing.T) {
	if spinner(0) == spinner(1) || spinner(0) != spinner(len(spinnerFrames)) {
		t.Error("the spinner must change each frame and loop")
	}
}

func TestAnswerHeader(t *testing.T) {
	want := " Claude Code  model: Claude Sonnet  step: plan or answer"
	if got := AnswerHeader("Claude Code", "Claude Sonnet", core.TaskArchitecture); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
