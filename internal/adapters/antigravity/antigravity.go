// Package antigravity is the provider adapter for Google Antigravity CLI (agy -p),
// which replaced Gemini CLI for free, Google AI Plus, Pro and Ultra users.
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

// Provider is the Antigravity CLI adapter.
type Provider struct{}

func (Provider) ID() string { return "antigravity" }

func (Provider) Name() string { return "Antigravity CLI" }

func (Provider) Website() string { return "antigravity.google" }

func (Provider) DefaultAccess() core.Access { return core.AccessFree }

// Detect checks that agy is installed and signed in.
// agy has no documented version flag, so only "agy login --status" runs:
// it exits with 0 when signed in and 1 when not, and a missing agy is not found.
func (Provider) Detect(ctx context.Context) (string, error) {
	return "", cli.SignedIn(ctx, "agy", "login", "--status")
}

// Run runs the prompt with "agy -p", allowed to edit files in the workspace
// but not to run terminal commands.
func (Provider) Run(ctx context.Context, prompt, model string, out io.Writer) (core.Usage, error) {
	args := []string{"-p", prompt, "--mode=accept-edits"}
	if model != "" {
		args = append(args, "--model", model)
	}
	return core.Usage{}, cli.Stream(ctx, out, "agy", args...)
}
