// Package claude is the provider adapter for Claude Code (claude -p).
package claude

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

// Provider is the Claude Code adapter.
type Provider struct{}

// ID returns the provider key.
func (Provider) ID() string { return "claude" }

// Name returns the name shown to the user.
func (Provider) Name() string { return "Claude Code" }

// Hint tells the user how to install and sign in.
func (Provider) Hint() string {
	return "Install: npm install -g @anthropic-ai/claude-code   Sign in: claude auth login"
}

// DefaultAccess is how this provider is usually paid for.
func (Provider) DefaultAccess() core.Access { return core.AccessSubscription }

// Detect checks that claude is installed and signed in.
// "claude auth status" exits with 0 when signed in and 1 when not.
func (Provider) Detect(ctx context.Context) (string, error) {
	version, err := cli.Version(ctx, "claude", "--version")
	if err != nil {
		return "", err
	}
	return version, cli.SignedIn(ctx, "claude", "auth", "status")
}

// Run runs the prompt with "claude -p", allowed to edit files in the current folder.
func (Provider) Run(ctx context.Context, prompt string, out io.Writer) error {
	return cli.Stream(ctx, out, "claude", "-p", prompt, "--permission-mode", "acceptEdits")
}
