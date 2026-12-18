package ui

import (
	"fmt"
	"strings"
	"time"

	"zeusai/internal/core"
)

var spinnerFrames = []rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")

func spinner(frame int) string { return string(spinnerFrames[frame%len(spinnerFrames)]) }

func elapsed(d time.Duration) string {
	d = d.Round(time.Second)
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	return fmt.Sprintf("%dmin %ds", int(d.Minutes()), int(d.Seconds())%60)
}

func stepName(task core.TaskType) string {
	if task == core.TaskArchitecture {
		return "plan or answer"
	}
	return words(string(task))
}

func AnswerHeader(provider, model string, task core.TaskType) string {
	return fmt.Sprintf(" %s  model: %s  step: %s", provider, model, stepName(task))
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
