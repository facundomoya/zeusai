// Package gemini is the provider adapter for Gemini CLI (gemini -p).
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

// Provider is the Gemini CLI adapter.
type Provider struct{}

func (Provider) ID() string { return "gemini" }

func (Provider) Name() string { return "Gemini CLI" }

func (Provider) Website() string { return "geminicli.com" }

// Free and Google AI Pro users moved to Antigravity CLI; Gemini CLI remains
// for Code Assist plans and API keys, so the access is not known up front.
func (Provider) DefaultAccess() core.Access { return core.AccessUnknown }

// Detect checks that gemini is installed.
// Gemini CLI has no documented sign-in check, so a signed-out user is found
// when a task first runs.
func (Provider) Detect(ctx context.Context) (string, error) {
	return cli.Version(ctx, "gemini", "--version")
}

// Run runs the prompt with "gemini -p", allowed to edit files.
func (Provider) Run(ctx context.Context, prompt, model string, out io.Writer) (core.Usage, error) {
	args := []string{"-p", prompt, "--approval-mode=auto_edit"}
	if model != "" {
		args = append(args, "-m", model)
	}
	return core.Usage{}, cli.Stream(ctx, out, "gemini", args...)
}
