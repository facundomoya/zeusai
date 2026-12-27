package git

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"zeusai/internal/adapters/cli"
	"zeusai/internal/ports"
)

const emptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

var _ ports.VersionControl = Git{}

type Git struct{}

func (Git) Repo(ctx context.Context, dir string) bool {
	_, err := run(ctx, dir, nil, "rev-parse", "--is-inside-work-tree")
	return err == nil
}

func (Git) Snapshot(ctx context.Context, dir string) (string, error) {
	var tree string
	err := withIndex(ctx, dir, func(env []string) error {
		out, err := run(ctx, dir, env, "write-tree")
		tree = strings.TrimSpace(out)
		return err
	})
	return tree, err
}

func (Git) Changed(ctx context.Context, dir, from, to string) ([]string, error) {
	if from == "" {
		from = "HEAD"
		if _, err := run(ctx, dir, nil, "rev-parse", "--verify", "--quiet", "HEAD"); err != nil {
			from = emptyTree
		}
	}
	out, err := run(ctx, dir, nil, "diff-tree", "-r", "-z", "--name-only", "--no-renames", "--relative", from, to)
	if err != nil || out == "" {
		return nil, err
	}
	return strings.Split(strings.TrimSuffix(out, "\x00"), "\x00"), nil
}

func (Git) Commit(ctx context.Context, dir, message string, files []string) error {
	return withList(files, func(list string) error {
		if _, err := run(ctx, dir, nil, "add", "--all", list, "--pathspec-file-nul"); err != nil {
			return err
		}
		_, err := run(ctx, dir, nil, "commit", "--only", "--message", message, list, "--pathspec-file-nul")
		return err
	})
}

func (Git) Restore(ctx context.Context, dir, snapshot string, files []string) error {
	return withList(files, func(list string) error {
		return withIndex(ctx, dir, func(env []string) error {
			_, err := run(ctx, dir, env, "restore", "--source", snapshot, "--staged", "--worktree", list, "--pathspec-file-nul")
			return err
		})
	})
}

func run(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	return cli.Output(ctx, env, "git", append([]string{"-C", dir, "--literal-pathspecs"}, args...)...)
}

func withIndex(ctx context.Context, dir string, use func(env []string) error) error {
	temp, err := os.MkdirTemp("", "zeus-index-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	path, err := run(ctx, dir, nil, "rev-parse", "--path-format=absolute", "--git-path", "index")
	if err != nil {
		return err
	}
	index, err := os.ReadFile(strings.TrimSpace(path))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	copied := filepath.Join(temp, "index")
	if err == nil {
		if err := os.WriteFile(copied, index, 0o600); err != nil {
			return err
		}
	}
	env := []string{"GIT_INDEX_FILE=" + copied}
	if _, err := run(ctx, dir, env, "add", "--all", "--", "."); err != nil {
		return err
	}
	return use(env)
}

func withList(files []string, use func(list string) error) error {
	list, err := os.CreateTemp("", "zeus-files-")
	if err != nil {
		return err
	}
	defer os.Remove(list.Name())
	_, err = list.WriteString(strings.Join(files, "\x00"))
	if err := errors.Join(err, list.Close()); err != nil {
		return err
	}
	return use("--pathspec-from-file=" + list.Name())
}
