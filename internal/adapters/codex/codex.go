// Package codex is the provider adapter for OpenAI Codex CLI (codex exec).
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

// Provider is the Codex CLI adapter.
type Provider struct{}

func (Provider) ID() string { return "codex" }

func (Provider) Name() string { return "Codex CLI" }

func (Provider) Website() string { return "learn.chatgpt.com/docs/codex/cli" }

func (Provider) DefaultAccess() core.Access { return core.AccessSubscription }

// Detect checks that codex is installed and signed in.
// "codex login status" exits with 0 when signed in.
func (Provider) Detect(ctx context.Context) (string, error) {
	version, err := cli.Version(ctx, "codex", "--version")
	if err != nil {
		return "", err
	}
	return version, cli.SignedIn(ctx, "codex", "login", "status")
}

// Run runs the prompt with "codex exec", allowed to edit files in the current folder
// (codex exec is read-only by default).
func (Provider) Run(ctx context.Context, prompt, model string, out io.Writer) (core.Usage, error) {
	args := []string{"exec", "--sandbox", "workspace-write"}
	if model != "" {
		args = append(args, "-m", model)
	}
	return core.Usage{}, cli.Stream(ctx, out, "codex", append(args, prompt)...)
}
