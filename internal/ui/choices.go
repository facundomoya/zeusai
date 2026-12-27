package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"zeusai/internal/core"
	"zeusai/internal/engine"
)

const maxUndoFiles = 8

func (a *app) answering() bool {
	return a.waiting() == engine.WaitAnswers && a.asked < len(a.job.Questions)
}

func (a *app) choices() []string {
	switch {
	case a.undoing != nil:
		return []string{"Yes, undo it", "No, keep the changes"}
	case a.askingCommits:
		return []string{"Yes, commit each finished task", "No, leave the changes uncommitted"}
	case a.answering():
		return a.job.Questions[a.asked].Options
	case a.waiting() == engine.WaitApproval:
		return []string{"Yes, build it", "No, cancel it"}
	}
	return nil
}

func fileList(files []string) string {
	if len(files) <= maxUndoFiles {
		return strings.Join(files, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(files[:maxUndoFiles], ", "), len(files)-maxUndoFiles)
}

func (a *app) moveChoice(step int) bool {
	n := len(a.choices())
	if n == 0 {
		return false
	}
	a.choice = (a.choice + step + n) % n
	a.refresh()
	return true
}

func (a *app) answer(typed string) tea.Cmd {
	q := a.job.Questions[a.asked]
	reply := typed
	if reply == "" && len(q.Options) > 0 {
		reply = q.Options[a.choice]
	}
	if reply == "" {
		return nil
	}
	a.input.Reset()
	a.input.SetHeight(1)
	a.replies = append(a.replies, q.Text+"\n"+reply)
	a.asked, a.choice = a.asked+1, 0
	if a.asked < len(a.job.Questions) {
		a.refresh()
		return nil
	}
	answers := strings.Join(a.replies, "\n\n")
	a.asked, a.replies = 0, nil
	a.log.add(yours, "", answers)
	a.job.Feedback = answers
	a.output.GotoBottom()
	defer a.refresh()
	return a.step(core.TaskUnderstand)
}

func (a *app) choiceBox(width int) string {
	header, text, help := "", "", ""
	switch {
	case a.undoing != nil:
		header, text = "Files that go back: "+fileList(a.undoing), "Undo the last request?"
		help = "Up/Down to choose, Enter to confirm. Esc keeps the changes."
	case a.askingCommits:
		text = "Commit after each finished task in " + filepath.Base(a.info.Folder) + "?"
		help = "Up/Down to choose, Enter to confirm. Zeus asks once per project; to change it for one request, say so in the request."
	case a.answering():
		if len(a.job.Questions) > 1 {
			header = fmt.Sprintf("Question %d of %d", a.asked+1, len(a.job.Questions))
		}
		text, help = a.job.Questions[a.asked].Text, "Type your answer and press Enter. Esc cancels."
		if len(a.choices()) > 0 {
			help = "Up/Down to choose, Enter to answer, or type your own answer. Esc cancels."
		}
	case a.waiting() == engine.WaitApproval:
		header, text = "Spec saved in "+a.job.SpecFile, "Build this spec?"
		help = "Up/Down to choose, Enter to confirm, or type what to change in the spec. Esc cancels."
	default:
		return ""
	}
	var b strings.Builder
	if header != "" {
		b.WriteString(muted.Render(header) + "\n")
	}
	b.WriteString(accent.Render(text) + "\n")
	for i, option := range a.choices() {
		mark := muted.Render("  ○ ")
		if i == a.choice {
			mark = accent.Render("> ● ")
		}
		b.WriteString("\n" + mark + option)
	}
	b.WriteString("\n\n" + muted.Render(help))
	return box.Width(width - 2).Render(b.String())
}
