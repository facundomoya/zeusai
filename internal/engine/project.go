package engine

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

const (
	slugWords   = 6
	ErrorPrefix = "Zeus could not"
)

func (e *Engine) Commits(ctx context.Context) (known, on bool, err error) {
	if !e.git.Repo(ctx, e.dir) {
		return true, false, nil
	}
	projectID, err := e.memory.ProjectID(ctx, e.dir)
	if err != nil {
		return false, false, err
	}
	return e.memory.Commits(ctx, projectID)
}

func (e *Engine) SetCommits(ctx context.Context, on bool) error {
	projectID, err := e.memory.ProjectID(ctx, e.dir)
	if err != nil {
		return err
	}
	return e.memory.SetCommits(ctx, projectID, on)
}

func (e *Engine) commit(ctx context.Context, projectID int64, job *Job, message string, out io.Writer) {
	on := job.Commits
	if on == nil {
		known, saved, err := e.memory.Commits(ctx, projectID)
		if err != nil || !known {
			return
		}
		on = &saved
	}
	if !*on || !e.git.Repo(ctx, e.dir) {
		return
	}
	committed, err := e.git.Commit(ctx, e.dir, message)
	switch {
	case err != nil:
		fmt.Fprintf(out, "\n\n%s commit: %s\n", ErrorPrefix, oneLine(err))
	case committed:
		fmt.Fprintf(out, "\n\nCommitted: %s\n", message)
	default:
		fmt.Fprint(out, "\n\nNothing new to commit for this task.\n")
	}
}

func (e *Engine) saveSpec(job *Job, out io.Writer) {
	if job.SpecFile == "" {
		job.SpecFile = filepath.Join(".zeus", "specs", time.Now().Format("2006-01-02")+"-"+slug(job.Request)+".md")
	}
	path := filepath.Join(e.dir, job.SpecFile)
	err := os.MkdirAll(filepath.Dir(path), 0o755)
	if err == nil {
		err = os.WriteFile(path, []byte("Request:\n"+job.Request+"\n\n"+job.Spec+"\n"), 0o644)
	}
	if err != nil {
		fmt.Fprintf(out, "\n\n%s save the spec: %s\n", ErrorPrefix, oneLine(err))
		return
	}
	fmt.Fprintf(out, "\n\nSaved the spec in %s\n", job.SpecFile)
}

func oneLine(err error) string {
	return strings.Join(strings.Fields(err.Error()), " ")
}

func slug(text string) string {
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if len(words) == 0 {
		return "spec"
	}
	return strings.Join(words[:min(len(words), slugWords)], "-")
}
