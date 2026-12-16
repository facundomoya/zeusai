// Package copilot is the provider adapter for GitHub Copilot CLI (copilot -p).
package copilot

import (
	"context"

	"zeusai/internal/adapters/cli"
	"zeusai/internal/core"
	"zeusai/internal/ports"
)

var _ ports.Provider = Provider{}

// Provider is the Copilot CLI adapter.
type Provider struct{}

// ID returns the provider key.
func (Provider) ID() string { return "copilot" }

// Name returns the name shown to the user.
func (Provider) Name() string { return "Copilot CLI" }

// Hint tells the user how to install and sign in.
func (Provider) Hint() string {
	return "Install: npm install -g @github/copilot   Sign in: copilot login"
}

// DefaultAccess is how this provider is usually paid for.
func (Provider) DefaultAccess() core.Access { return core.AccessSubscription }

// Detect checks that copilot is installed.
// Copilot CLI has no documented sign-in check, and Zeus never reads another
// tool's credentials, so a signed-out user is found when a task first runs.
func (Provider) Detect(ctx context.Context) (string, error) {
	return cli.Version(ctx, "copilot", "version")
}
