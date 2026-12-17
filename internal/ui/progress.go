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
	done   bool
}

func (a *app) progress() string {
	var b strings.Builder
	for _, task := range append([]core.TaskType{core.TaskArchitecture}, engine.BuildSteps...) {
		icon, detail := muted.Render("○"), ""
		if c, ok := a.info.Tasks.Choice(task); ok {
			detail = c.Model.Name
		}
		r := a.results[task]
		ran := r.done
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
		if task == core.TaskImplement && len(a.taskNames) > 0 {
			a.tasks(&b)
		} else if a.running && task == a.task {
			a.doing(&b, "     ")
		}
	}
	return b.String()
}

func (a *app) tasks(b *strings.Builder) {
	for i, name := range a.taskNames {
		icon := muted.Render("○")
		switch {
		case i < a.tasksDone:
			icon = green.Render("✓")
		case i == a.tasksDone && a.running && a.task == core.TaskImplement:
			icon = accent.Render(spinner(a.frame))
		case i == a.tasksDone && a.results[core.TaskImplement].failed:
			icon = red.Render("✗")
		}
		fmt.Fprintf(b, "     %s %s\n", icon, name)
		if i == a.tasksDone && a.running && a.task == core.TaskImplement {
			a.doing(b, "         ")
		}
	}
}

func (a *app) doing(b *strings.Builder, indent string) {
	fmt.Fprintf(b, "%s%s  %s\n", indent, a.activity, muted.Render(elapsed(time.Since(a.started))))
}
