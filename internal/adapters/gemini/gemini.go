package gemini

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

func (Provider) ID() string { return "gemini" }

func (Provider) Name() string { return "Gemini CLI" }

func (Provider) Website() string { return "geminicli.com" }

func (Provider) DefaultAccess() core.Access { return core.AccessUnknown }

func (Provider) Detect(ctx context.Context) (string, error) {
	return cli.Version(ctx, "gemini", "--version")
}

func (Provider) Run(ctx context.Context, prompt, model string, _ core.RunOptions, out io.Writer) (core.Usage, error) {
	args := []string{"-p", prompt, "--approval-mode=auto_edit"}
	if model != "" {
		args = append(args, "-m", model)
	}
	return core.Usage{}, cli.Stream(ctx, out, "gemini", args...)
}
