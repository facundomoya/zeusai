package ui

import (
	"strings"
	"testing"
	"time"

	"zeusai/internal/core"
)

func TestProviderLineShowsWhenALimitEnds(t *testing.T) {
	resetAt := time.Date(2026, 12, 16, 15, 30, 0, 0, time.Local)
	line := plain(ProviderLine("Claude Code", core.ProviderState{Status: core.StatusLimitReached, ResetAt: resetAt, Version: "2.1"}))

	if !strings.Contains(line, "limit reached") || !strings.Contains(line, "until Dec 16 15:30") {
		t.Errorf("line = %q, want the limit and when it ends", line)
	}
}
