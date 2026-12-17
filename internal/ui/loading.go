package ui

import (
	"fmt"
	"strings"
	"time"

	"zeusai/internal/core"
)

const loadingWidth = 7

func loadingBar(frame int) string {
	steps := loadingWidth - 3
	pos := frame % (2 * steps)
	if pos > steps {
		pos = 2*steps - pos
	}
	return strings.Repeat("▱", pos) + "▰▰▰" + strings.Repeat("▱", steps-pos)
}

func AnswerHeader(provider, model string, task core.TaskType) string {
	return fmt.Sprintf(" %s  model: %s  task: %s", provider, model, words(string(task)))
}

func usageLine(took time.Duration, u core.Usage) string {
	parts := append([]string{"Took " + took.Round(100*time.Millisecond).String()}, amounts(u.InputTokens, u.OutputTokens, u.PremiumRequests)...)
	return strings.Join(parts, " · ")
}

func amounts(in, out, premium int) []string {
	var parts []string
	if in > 0 {
		parts = append(parts, fmt.Sprintf("%d tokens in", in))
	}
	if out > 0 {
		parts = append(parts, fmt.Sprintf("%d tokens out", out))
	}
	if premium > 0 {
		parts = append(parts, fmt.Sprintf("%d premium requests", premium))
	}
	return parts
}
