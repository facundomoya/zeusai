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

// ID returns the provider key.
func (Provider) ID() string { return "codex" }

// Name returns the name shown to the user.
func (Provider) Name() string { return "Codex CLI" }

// Hint tells the user how to install and sign in.
func (Provider) Hint() string {
	return "Install: npm install -g @openai/codex   Sign in: codex login"
}

// DefaultAccess is how this provider is usually paid for.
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
func (Provider) Run(ctx context.Context, prompt string, out io.Writer) error {
	return cli.Stream(ctx, out, "codex", "exec", "--sandbox", "workspace-write", prompt)
}
