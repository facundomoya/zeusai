package antigravity

import (
	"context"
	"io"

	"zeusai/internal/adapters/cli"
	"zeusai/internal/core"
	"zeusai/internal/ports"
)

var (
	_ ports.Provider = Provider{}
	_ ports.Runner   = Provider{}
)

type Provider struct{}

func (Provider) ID() string { return "antigravity" }

func (Provider) Name() string { return "Antigravity CLI" }

func (Provider) Website() string { return "antigravity.google" }

func (Provider) DefaultAccess() core.Access { return core.AccessFree }

func (Provider) Detect(ctx context.Context) (string, error) {
	return "", cli.SignedIn(ctx, "agy", "login", "--status")
}

func (Provider) Run(ctx context.Context, prompt, model string, _ bool, out io.Writer) (core.Usage, error) {
	args := []string{"-p", prompt, "--mode=accept-edits"}
	if model != "" {
		args = append(args, "--model", model)
	}
	return core.Usage{}, cli.Stream(ctx, out, "agy", args...)
}
