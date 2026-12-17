package engine

import (
	"strings"

	"zeusai/internal/core"
	"zeusai/internal/memory"
)

const (
	PlanMarker   = "ZEUS PLAN"
	reportLength = 2000
)

var BuildSteps = []core.TaskType{core.TaskImplement, core.TaskTests, core.TaskExplain}

type Job struct {
	Request  string
	Feedback string
	Plan     string
	Answered bool
	reports  map[core.TaskType]string
}

func NewJob(request string) *Job {
	return &Job{Request: request, reports: map[core.TaskType]string{}}
}

func (j *Job) finish(task core.TaskType, answer string) {
	j.reports[task] = answer
	if task == core.TaskArchitecture {
		j.Answered = !strings.Contains(answer, PlanMarker)
		j.Plan = strings.TrimSpace(strings.Replace(answer, PlanMarker, "", 1))
		j.Feedback = ""
	}
}

func (j *Job) prompt(task core.TaskType) string {
	request := "\n\nThe request:\n" + j.Request
	plan := "\n\nThe approved plan:\n" + j.Plan
	switch task {
	case core.TaskArchitecture:
		p := "You are the planning step of Zeus, which hands each step of a request to a different AI. " +
			"If the request only asks a question and needs no change to the files, answer it. " +
			"Otherwise do not change any files: reply with a short plan that says what to change, in which files, and how to check it, " +
			"and end your reply with a line that says exactly: " + PlanMarker + request
		if j.Feedback != "" {
			p += "\n\nYour previous plan:\n" + j.Plan + "\n\nThe user asked for these changes to it:\n" + j.Feedback
		}
		return p
	case core.TaskImplement:
		return "You are the implementation step of Zeus. Make the change the user asked for, following the approved plan." + request + plan
	case core.TaskTests:
		return "You are the testing step of Zeus. Another AI just made the change below. Add or update tests for it, run them, and fix what fails." +
			request + plan + j.report(core.TaskImplement, "implementation")
	default:
		return "You are the last step of Zeus. In the language of the request, explain briefly and simply what was done and how to try it. Do not change any files." +
			request + plan + j.report(core.TaskImplement, "implementation") + j.report(core.TaskTests, "testing")
	}
}

func (j *Job) report(task core.TaskType, step string) string {
	return "\n\nWhat the " + step + " step reported:\n" + memory.Tail(j.reports[task], reportLength)
}
