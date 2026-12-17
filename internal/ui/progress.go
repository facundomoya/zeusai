package ui

import (
	"fmt"
	"strings"
	"time"

	"zeusai/internal/core"
	"zeusai/internal/engine"
)

type stepResult struct {
	took   time.Duration
	failed bool
}

func (a *app) progress() string {
	var b strings.Builder
	for _, task := range append([]core.TaskType{core.TaskArchitecture}, engine.BuildSteps...) {
		icon, detail := muted.Render("○"), ""
		if c, ok := a.info.Tasks.Choice(task); ok {
			detail = c.Model.Name
		}
		r, ran := a.results[task]
		switch {
		case a.running && task == a.task:
			icon = accent.Render(spinner(a.frame))
		case ran && r.failed:
			icon = red.Render("✗")
		case ran:
			icon, detail = green.Render("✓"), detail+"  "+elapsed(r.took)
		case a.approving && task == engine.BuildSteps[0]:
			detail += "  waiting for your OK"
		}
		fmt.Fprintf(&b, " %s %-16s %s\n", icon, stepName(task), muted.Render(detail))
		if a.running && task == a.task {
			fmt.Fprintf(&b, "     %s  %s\n", a.activity, muted.Render(elapsed(time.Since(a.started))))
		}
	}
	return b.String()
}
