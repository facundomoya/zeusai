package engine

import (
	"strings"

	"zeusai/internal/core"
	"zeusai/internal/memory"
)

const (
	SpecMarker      = "ZEUS SPEC"
	ShortMarker     = "ZEUS SHORT"
	QuestionsMarker = "ZEUS QUESTIONS"
	TaskPrefix      = "TASK:"
	CheckPrefix     = "CHECK:"
	QuestionPrefix  = "QUESTION:"
	OptionPrefix    = "OPTION:"
	CommitsPrefix   = "COMMITS:"
	PassPrefix      = "PASS:"
	FailPrefix      = "FAIL:"
	maxRounds       = 2
	reportLength    = 2000
)

type Wait int

const (
	WaitNone Wait = iota
	WaitAnswers
	WaitApproval
)

type Question struct {
	Text    string
	Options []string
}

type Job struct {
	Request   string
	Feedback  string
	Spec      string
	SpecFile  string
	Files     []string
	Answered  bool
	Short     bool
	Waiting   Wait
	Tasks     []string
	Checks    []string
	Questions []Question
	Commits   *bool
	Done      int
	Round     int
	Fixing    bool
	Passed    int
	Failed    int
	reports   map[core.TaskType]string
	changes   *changes
}

func NewJob(request string) *Job {
	return &Job{Request: request, reports: map[core.TaskType]string{}}
}

func (j *Job) TasksLeft() bool { return j.Done < len(j.Tasks) }

func (j *Job) Next(after core.TaskType) core.TaskType {
	switch {
	case after == core.TaskUnderstand && !j.Answered && j.Waiting == WaitNone:
		return core.TaskBuild
	case after == core.TaskBuild && j.TasksLeft():
		return core.TaskBuild
	case after == core.TaskBuild:
		return core.TaskVerify
	case after == core.TaskVerify && j.Fixing:
		return core.TaskBuild
	case after == core.TaskVerify && !j.Short:
		return core.TaskClose
	}
	return ""
}

func (j *Job) commitMessage(task core.TaskType) string {
	switch {
	case task == core.TaskVerify:
		return "add the tests for the checks"
	case j.Fixing:
		return "fix the failing checks"
	}
	return j.current()
}

func (j *Job) current() string {
	if j.Short {
		return strings.Join(j.Tasks, ", ")
	}
	return j.Tasks[j.Done]
}

func (j *Job) finish(task core.TaskType, answer string) {
	switch task {
	case core.TaskUnderstand:
		j.understood(answer)
	case core.TaskBuild:
		j.reports[task] += answer + "\n"
		switch {
		case j.Fixing:
			j.Fixing = false
		case j.Short:
			j.Done = len(j.Tasks)
		default:
			j.Done++
		}
	case core.TaskVerify:
		j.reports[task] = answer
		j.Passed, j.Failed = countChecks(answer)
		if j.Failed > 0 && j.Round < maxRounds {
			j.Round++
			j.Fixing = true
		}
	default:
		j.reports[task] = answer
	}
}

func countChecks(answer string) (passed, failed int) {
	for _, line := range strings.Split(answer, "\n") {
		line = strings.TrimLeft(line, " \t\r-*`")
		if strings.HasPrefix(line, PassPrefix) {
			passed++
		}
		if strings.HasPrefix(line, FailPrefix) {
			failed++
		}
	}
	return passed, failed
}

func (j *Job) understood(answer string) {
	j.Waiting, j.Answered, j.Short = WaitNone, false, false
	switch {
	case strings.Contains(answer, QuestionsMarker):
		j.Waiting = WaitAnswers
	case strings.Contains(answer, SpecMarker):
		j.Waiting = WaitApproval
	case strings.Contains(answer, ShortMarker):
		j.Short = true
	default:
		j.Answered = true
	}
	j.Spec = strings.TrimSpace(strings.NewReplacer(QuestionsMarker, "", SpecMarker, "", ShortMarker, "").Replace(answer))
	j.Feedback, j.Tasks, j.Checks, j.Questions, j.Done = "", nil, nil, nil, 0
	for _, line := range strings.Split(j.Spec, "\n") {
		line = strings.TrimSpace(line)
		if name, ok := strings.CutPrefix(line, TaskPrefix); ok && strings.TrimSpace(name) != "" {
			j.Tasks = append(j.Tasks, strings.TrimSpace(name))
		}
		if check, ok := strings.CutPrefix(line, CheckPrefix); ok && strings.TrimSpace(check) != "" {
			j.Checks = append(j.Checks, strings.TrimSpace(check))
		}
		if question, ok := strings.CutPrefix(line, QuestionPrefix); ok && strings.TrimSpace(question) != "" {
			j.Questions = append(j.Questions, Question{Text: strings.TrimSpace(question)})
		}
		if option, ok := strings.CutPrefix(line, OptionPrefix); ok && strings.TrimSpace(option) != "" && len(j.Questions) > 0 {
			last := &j.Questions[len(j.Questions)-1]
			last.Options = append(last.Options, strings.TrimSpace(option))
		}
		if answer, ok := strings.CutPrefix(line, CommitsPrefix); ok {
			on := strings.EqualFold(strings.TrimSpace(answer), "yes")
			j.Commits = &on
		}
	}
	if len(j.Tasks) == 0 {
		j.Tasks = []string{j.Request}
	}
}

func (j *Job) prompt(task core.TaskType) string {
	request := "\n\nWrite everything you say, including your progress notes, in the language of the request.\n\nThe request:\n" + j.Request
	spec := "\n\nThe plan:\n" + j.Spec
	switch task {
	case core.TaskUnderstand:
		p := "You are the first step of Zeus, which hands each step of a request to a different AI. Read the code the request is about before you decide, and do not change any files. " +
			"If the request only asks a question, answer it. " +
			"If you need answers from the user before you can plan the change, ask only the questions you really need. Write each one on its own line starting with \"" + QuestionPrefix + " \" and, when the answer is a choice, put two to four likely answers under it, each on its own line starting with \"" + OptionPrefix + " \". Then end your reply with a line that says exactly: " + QuestionsMarker + ". " +
			"If the change is big or risky, that is more than two tasks, more than two files, or a change to stored data, security or an interface other code depends on, write a short spec that says what changes and why and in which files, with its tasks and checks, and end your reply with a line that says exactly: " + SpecMarker + ". " +
			"Otherwise it is small: list its tasks and checks and end your reply with a line that says exactly: " + ShortMarker + ". " +
			"Write each task on its own line starting with \"" + TaskPrefix + " \" and each check on its own line starting with \"" + CheckPrefix + " \", in the language of the request. " +
			"Keep each task to a few lowercase words, because it becomes its commit message, and put the details in the spec. " +
			"A check is a result of the change that a test, an API call, a build or a linter can prove, for the backend or the frontend; when only a person can judge it, say what to look at by hand. Never write a check about git, since Zeus may commit each task. " +
			"Only if the request says whether to commit, add a line \"" + CommitsPrefix + " yes\" or \"" + CommitsPrefix + " no\"." + request
		if len(j.Files) > 0 {
			p += "\n\nThe user attached these files. Read them before you answer. The other steps will not see them, so put in your reply everything they need from them:\n" + strings.Join(j.Files, "\n")
		}
		if j.Feedback != "" {
			p += "\n\nYour previous reply:\n" + j.Spec + "\n\nThe user replied:\n" + j.Feedback
		}
		return p
	case core.TaskBuild:
		if j.Fixing {
			return "You are the build step of Zeus. The verify step found checks that fail. Fix the code so they pass, without weakening the checks or the tests." +
				request + spec + j.report(core.TaskVerify, "verify")
		}
		p := "You are the build step of Zeus. Follow the plan. Do only this task now: " + j.current() +
			"\nWrite or update the test for it first, then the code that makes it pass. You cannot run commands in this step."
		if j.Short {
			p = "You are the build step of Zeus. Follow the plan and do all its tasks now: " + j.current() +
				"\nWrite or update the tests first, then the code that makes them pass. You cannot run commands in this step."
		}
		if j.Done > 0 {
			p += "\nThese tasks are already done: " + strings.Join(j.Tasks[:j.Done], "; ")
		}
		return p + request + spec
	case core.TaskVerify:
		return "You are the verify step of Zeus. Another AI just built the change below. For each check, add a test if one is missing and run it, and run the project's build and linter if it has them. " +
			"Change only tests, never the code being checked. End your reply with one line per check: \"" + PassPrefix + " <check>\" or \"" + FailPrefix + " <check> - <why>\". " +
			"If something stops you from running commands at all, say so and do not write any of those lines." +
			request + "\n\nThe checks:\n" + strings.Join(j.Checks, "\n") + j.report(core.TaskBuild, "build")
	default:
		return "You are the last step of Zeus. Say briefly what was verified, what is still pending or must be checked by hand, and the next step. Do not change any files." +
			request + spec + j.report(core.TaskBuild, "build") + j.report(core.TaskVerify, "verify")
	}
}

func (j *Job) report(task core.TaskType, step string) string {
	return "\n\nWhat the " + step + " step reported:\n" + memory.Tail(j.reports[task], reportLength)
}
