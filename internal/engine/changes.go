package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"zeusai/internal/core"
)

const undoMessage = "undo the last request"

type changes struct {
	request   string
	before    string
	after     string
	mine      []string
	committed bool
}

func (e *Engine) track(ctx context.Context, job *Job, out io.Writer) {
	if job.changes != nil || !e.git.Repo(ctx, e.dir) {
		return
	}
	c := &changes{request: job.Request}
	job.changes, e.last = c, c
	before, err := e.git.Snapshot(ctx, e.dir)
	if err == nil {
		c.mine, err = e.git.Changed(ctx, e.dir, "", before)
	}
	if err != nil {
		fmt.Fprintf(out, "%s follow the changes of this request, so it will not commit them and /undo will not work: %s\n\n", ErrorPrefix, oneLine(err))
		return
	}
	c.mine = slices.DeleteFunc(c.mine, func(f string) bool { return f == job.specPath() })
	c.before, c.after = before, before
}

func (e *Engine) tracked(ctx context.Context, job *Job) {
	if c := job.changes; c != nil && c.before != "" {
		c.after, _ = e.git.Snapshot(context.WithoutCancel(ctx), e.dir)
	}
}

func (e *Engine) untouched(ctx context.Context, job *Job) bool {
	c := job.changes
	if c == nil || c.before == "" {
		return false
	}
	now, err := e.git.Snapshot(ctx, e.dir)
	if err != nil {
		return false
	}
	files, err := e.git.Changed(ctx, e.dir, c.before, now)
	return err == nil && len(files) == 0
}

func (e *Engine) commit(ctx context.Context, projectID int64, job *Job, message string, out io.Writer) {
	c := job.changes
	if c == nil || c.before == "" || !e.commits(ctx, projectID, job) {
		return
	}
	files, skipped, err := e.uncommitted(ctx, c, job.specPath())
	if err == nil && len(files) > 0 {
		err = e.git.Commit(ctx, e.dir, message, files)
	}
	switch {
	case err != nil:
		fmt.Fprintf(out, "\n\n%s commit: %s\n", ErrorPrefix, oneLine(err))
		return
	case len(files) > 0:
		c.committed = true
		fmt.Fprintf(out, "\n\nCommitted: %s\n", message)
	default:
		fmt.Fprint(out, "\n\nNothing new to commit for this task.\n")
	}
	if len(skipped) > 0 {
		fmt.Fprintf(out, "Not committed, because they already had your own changes: %s\n", strings.Join(skipped, ", "))
	}
}

func (e *Engine) commits(ctx context.Context, projectID int64, job *Job) bool {
	if job.Commits != nil {
		return *job.Commits
	}
	known, on, err := e.memory.Commits(ctx, projectID)
	return err == nil && known && on
}

func (e *Engine) uncommitted(ctx context.Context, c *changes, spec string) (files, skipped []string, err error) {
	now, err := e.git.Snapshot(ctx, e.dir)
	if err != nil {
		return nil, nil, err
	}
	touched, err := e.git.Changed(ctx, e.dir, c.before, now)
	if err != nil {
		return nil, nil, err
	}
	pending, err := e.git.Changed(ctx, e.dir, "", now)
	if err != nil {
		return nil, nil, err
	}
	for _, f := range pending {
		switch {
		case f != spec && !slices.Contains(touched, f):
		case slices.Contains(c.mine, f):
			skipped = append(skipped, f)
		default:
			files = append(files, f)
		}
	}
	return files, skipped, nil
}

func (e *Engine) Changes(ctx context.Context) ([]string, error) {
	if !e.git.Repo(ctx, e.dir) {
		return nil, errors.New("undo needs git, and this folder is not a git repository")
	}
	if e.last == nil || e.last.after == "" {
		return nil, errors.New("there is nothing to undo, Zeus only undoes the last request since you opened it")
	}
	files, err := e.git.Changed(ctx, e.dir, e.last.before, e.last.after)
	if err == nil && len(files) == 0 {
		err = errors.New("there is nothing to undo, the last request did not change any files")
	}
	return files, err
}

func (e *Engine) Undo(ctx context.Context) error {
	files, err := e.Changes(ctx)
	if err != nil {
		return err
	}
	now, err := e.git.Snapshot(ctx, e.dir)
	if err != nil {
		return err
	}
	later, err := e.git.Changed(ctx, e.dir, e.last.after, now)
	if err != nil {
		return err
	}
	if edited := slices.DeleteFunc(later, func(f string) bool { return !slices.Contains(files, f) }); len(edited) > 0 {
		return fmt.Errorf("nothing was undone, because these files changed after the request: %s", strings.Join(edited, ", "))
	}
	c := e.last
	if err := e.git.Restore(ctx, e.dir, c.before, files); err != nil {
		return err
	}
	e.last = nil
	if err := e.forgetUndone(ctx, c.request); err != nil {
		return err
	}
	if !c.committed {
		return nil
	}
	pending, err := e.git.Changed(ctx, e.dir, "", c.before)
	if err == nil {
		files = slices.DeleteFunc(pending, func(f string) bool { return !slices.Contains(files, f) || slices.Contains(c.mine, f) })
	}
	if err == nil && len(files) > 0 {
		err = e.git.Commit(ctx, e.dir, undoMessage, files)
	}
	if err != nil {
		return fmt.Errorf("the files are back, but %s commit that: %w", ErrorPrefix, err)
	}
	return nil
}

func (e *Engine) forgetUndone(ctx context.Context, request string) error {
	projectID, err := e.memory.ProjectID(ctx, e.dir)
	if err != nil {
		return err
	}
	return e.memory.AddMemory(ctx, core.Memory{ProjectID: projectID, CreatedAt: time.Now(), Kind: core.MemorySummary, Content: "Task: " + request + "\nResult: the user undid this task, so its changes are no longer in the project."})
}
