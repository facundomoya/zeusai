package git

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	"zeusai/internal/adapters/cli"
	"zeusai/internal/ports"
)

var _ ports.VersionControl = Git{}

type Git struct{}

func (Git) Repo(ctx context.Context, dir string) bool {
	_, err := cli.Run(ctx, "git", "-C", dir, "rev-parse", "--is-inside-work-tree")
	return err == nil
}

func (Git) Commit(ctx context.Context, dir, message string) (bool, error) {
	if out, err := cli.Run(ctx, "git", "-C", dir, "add", "--all"); err != nil {
		return false, fmt.Errorf("%s", cmp.Or(out, err.Error()))
	}
	out, err := cli.Run(ctx, "git", "-C", dir, "commit", "--message", message)
	switch {
	case err == nil:
		return true, nil
	case strings.Contains(out, "nothing to commit"):
		return false, nil
	}
	return false, fmt.Errorf("%s", cmp.Or(out, err.Error()))
}
