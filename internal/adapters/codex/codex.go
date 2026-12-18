package codex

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

func (Provider) ID() string { return "codex" }

func (Provider) Name() string { return "Codex CLI" }

func (Provider) Website() string { return "learn.chatgpt.com/docs/codex/cli" }

func (Provider) DefaultAccess() core.Access { return core.AccessSubscription }

func (Provider) Detect(ctx context.Context) (string, error) {
	version, err := cli.Version(ctx, "codex", "--version")
	if err != nil {
		return "", err
	}
	return version, cli.SignedIn(ctx, "codex", "login", "status")
}

func (Provider) Run(ctx context.Context, prompt, model string, _ core.RunOptions, out io.Writer) (core.Usage, error) {
	args := []string{"exec", "--sandbox", "workspace-write"}
	if model != "" {
		args = append(args, "-m", model)
	}
	return core.Usage{}, cli.Stream(ctx, out, "codex", append(args, prompt)...)
}
