package memory

import (
	"strings"
	"testing"

	"zeusai/internal/core"
)

func TestSummaryKeepsTheEndOfALongAnswer(t *testing.T) {
	answer := strings.Repeat("á", 1000) + "done"

	s := Summary("add a login page", "Claude Code, model Sonnet", answer)

	if !strings.HasPrefix(s, "Task: add a login page\nDone by: Claude Code, model Sonnet\nResult: ...") || !strings.HasSuffix(s, "done") {
		t.Errorf("summary = %q", s[:80])
	}
	if n := len([]rune(s[strings.Index(s, "Result: ")+8:])); n != resultLength+3 {
		t.Errorf("result has %d runes, want %d", n, resultLength+3)
	}
}

func TestContext(t *testing.T) {
	if got := Context(nil, "fix the bug"); got != "fix the bug" {
		t.Errorf("without memories the prompt must go as written, got %q", got)
	}
	got := Context([]core.Memory{
		{Kind: core.MemoryNote, Content: "Use tabs."},
		{Kind: core.MemorySummary, Content: "Task: add login"},
	}, "fix the bug")
	for _, want := range []string{"[Note from the user]\nUse tabs.", "[Earlier task]\nTask: add login", "The task:\nfix the bug"} {
		if !strings.Contains(got, want) {
			t.Errorf("context is missing %q:\n%s", want, got)
		}
	}
	if !strings.HasSuffix(got, "fix the bug") {
		t.Error("the prompt must come last and unchanged")
	}
}
