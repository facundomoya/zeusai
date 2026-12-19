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
	for _, task := range core.TaskTypes {
		if task == core.TaskClose && a.seen.Short {
			continue
		}
		icon, detail := muted.Render("○"), ""
		if c, ok := a.info.Tasks.Choice(task); ok {
			detail = c.Model.Name
		}
		r := a.results[task]
		switch {
		case (a.running && task == a.task) || (a.askingCommits && task == core.TaskBuild):
			icon = accent.Render(spinner(a.frame))
		case r.done && r.failed:
			icon = red.Render("✗")
		case r.done:
			icon, detail = green.Render("✓"), detail+"  "+elapsed(r.took)
		}
		switch {
		case a.askingCommits && task == core.TaskBuild:
			detail += "  waiting for your answer"
		case a.waiting() == engine.WaitAnswers && task == core.TaskUnderstand:
			detail += "  waiting for your answers"
		case a.waiting() == engine.WaitApproval && task == core.TaskBuild:
			detail += "  waiting for your OK"
		case task == core.TaskVerify && a.seen.Passed+a.seen.Failed > 0:
			detail += fmt.Sprintf("  %d of %d checks passed", a.seen.Passed, a.seen.Passed+a.seen.Failed)
		}
		fmt.Fprintf(&b, " %s %-16s %s\n", icon, stepName(task), muted.Render(detail))
		if task == core.TaskBuild && a.seen.Waiting == engine.WaitNone && !a.seen.Answered && len(a.seen.Tasks) > 0 {
			a.tasks(&b)
		} else if a.running && task == a.task {
			a.doing(&b, "     ")
		}
	}
	return b.String()
}

func (a *app) tasks(b *strings.Builder) {
	building := a.running && a.task == core.TaskBuild
	for i, name := range a.seen.Tasks {
		current := i == a.seen.Done || (a.seen.Short && i > a.seen.Done)
		icon := muted.Render("○")
		switch {
		case i < a.seen.Done:
			icon = green.Render("✓")
		case current && building:
			icon = accent.Render(spinner(a.frame))
		case current && a.results[core.TaskBuild].failed:
			icon = red.Render("✗")
		}
		fmt.Fprintf(b, "     %s %s\n", icon, name)
		if current && building && (!a.seen.Short || i == len(a.seen.Tasks)-1) {
			a.doing(b, "         ")
		}
	}
	for round := 1; round <= a.seen.Round; round++ {
		icon := green.Render("✓")
		fixing := building && a.seen.Fixing && round == a.seen.Round
		if fixing {
			icon = accent.Render(spinner(a.frame))
		} else if round == a.seen.Round && a.seen.Fixing {
			icon = muted.Render("○")
		}
		fmt.Fprintf(b, "     %s fix the failed checks, round %d\n", icon, round)
		if fixing {
			a.doing(b, "         ")
		}
	}
}

func (a *app) doing(b *strings.Builder, indent string) {
	fmt.Fprintf(b, "%s%s  %s\n", indent, a.activity, muted.Render(elapsed(time.Since(a.started))))
}
