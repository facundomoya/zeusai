package ui

import (
	"fmt"
	"strings"
	"time"

	"zeusai/internal/core"
)

const loadingWidth = 7

// loadingBar returns a bar with three filled cells that bounce from side to side.
func loadingBar(frame int) string {
	steps := loadingWidth - 3
	pos := frame % (2 * steps)
	if pos > steps {
		pos = 2*steps - pos
	}
	return strings.Repeat("▱", pos) + "▰▰▰" + strings.Repeat("▱", steps-pos)
}

// AnswerHeader names the AI, model and task type of an answer,
// such as "Claude Code  model: Claude Sonnet  task: debug".
func AnswerHeader(provider, model string, task core.TaskType) string {
	return fmt.Sprintf(" %s  model: %s  task: %s", provider, model, words(string(task)))
}

// usageLine sums up a finished task, such as "Took 6.2s · 6573 tokens in · 12 tokens out".
// What the AI tool does not report is left out.
func usageLine(took time.Duration, u core.Usage) string {
	parts := []string{"Took " + took.Round(100*time.Millisecond).String()}
	if u.InputTokens > 0 {
		parts = append(parts, fmt.Sprintf("%d tokens in", u.InputTokens))
	}
	if u.OutputTokens > 0 {
		parts = append(parts, fmt.Sprintf("%d tokens out", u.OutputTokens))
	}
	if u.PremiumRequests > 0 {
		parts = append(parts, fmt.Sprintf("%d premium requests", u.PremiumRequests))
	}
	return strings.Join(parts, " · ")
}
