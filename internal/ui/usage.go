package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"zeusai/internal/core"
	"zeusai/internal/engine"
)

func usageReport(r engine.Report, providers []ProviderRow, now time.Time) string {
	var b strings.Builder
	b.WriteString(accent.Render("Usage") + "\n")
	shown := false
	for _, p := range providers {
		lines := totalLine("today", r.Today, p.ID) + totalLine("last 7 days", r.Week, p.ID)
		for _, w := range r.Windows {
			if w.Provider == p.ID && now.Before(w.ResetAt) {
				lines += fmt.Sprintf("   %-14s %s\n", w.Name+" plan", planUsed(w.Used)+muted.Render(", renews "+w.ResetAt.Local().Format("Jan 2 15:04")))
			}
		}
		if lines != "" {
			b.WriteString(" " + p.Name + "\n" + lines)
			shown = true
		}
	}
	if !shown {
		b.WriteString(muted.Render(" No tasks in the last 7 days.") + "\n")
	}
	return b.String()
}

func totalLine(label string, totals []core.UsageTotal, provider string) string {
	i := slices.IndexFunc(totals, func(t core.UsageTotal) bool { return t.Provider == provider })
	if i < 0 {
		return ""
	}
	t := totals[i]
	tasks := fmt.Sprintf("%d tasks", t.Tasks)
	if t.Tasks == 1 {
		tasks = "1 task"
	}
	parts := append([]string{tasks}, amounts(t.InputTokens, t.OutputTokens, t.PremiumRequests)...)
	return fmt.Sprintf("   %-14s %s\n", label, muted.Render(strings.Join(parts, " · ")))
}

func planUsed(used float64) string {
	text := fmt.Sprintf("%.0f%% used", used*100)
	switch {
	case used >= 0.9:
		return red.Render(text)
	case used >= 0.7:
		return accent.Render(text)
	default:
		return green.Render(text)
	}
}
