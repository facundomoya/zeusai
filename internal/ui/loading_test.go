package ui

import (
	"strings"
	"sync"
	"testing"
	"time"
)

// syncBuilder is a strings.Builder safe for the loading goroutine.
type syncBuilder struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *syncBuilder) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuilder) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestLoading(t *testing.T) {
	var out syncBuilder
	l := StartLoading(&out)
	time.Sleep(50 * time.Millisecond)
	if !strings.Contains(out.String(), "ZEUS") {
		t.Fatalf("no loading bar shown: %q", out.String())
	}

	l.Write([]byte("the answer"))
	l.Stop() // a second stop must be harmless
	time.Sleep(200 * time.Millisecond)

	got := out.String()
	if !strings.HasSuffix(got, "the answer") {
		t.Errorf("the bar kept drawing after the answer: %q", got)
	}
}

func TestLoadingBar(t *testing.T) {
	tests := []struct {
		frame int
		want  string
	}{
		{0, "▰▰▰▱▱▱▱"},
		{1, "▱▰▰▰▱▱▱"},
		{4, "▱▱▱▱▰▰▰"}, // right edge
		{5, "▱▱▱▰▰▰▱"}, // bouncing back
	}
	for _, tt := range tests {
		if got := loadingBar(tt.frame); got != tt.want {
			t.Errorf("loadingBar(%d) = %q, want %q", tt.frame, got, tt.want)
		}
	}
}

func TestAnswerHeader(t *testing.T) {
	if got := AnswerHeader("Claude Code", ""); got != " Claude Code  model: default" {
		t.Errorf("got %q", got)
	}
}
