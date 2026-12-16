package ports

import (
	"context"
	"io"

	"zeusai/internal/core"
)

// Provider is one AI the user can run tasks with, used through its official tool or API.
type Provider interface {
	ID() string   // stable key, e.g. "claude"
	Name() string // shown to the user, e.g. "Claude Code"
	Hint() string // how to install or sign in, shown when the provider is not ready

	// DefaultAccess is the usual way this provider is paid for. Setup starts
	// from it, and pay-per-use providers start disabled.
	DefaultAccess() core.Access

	// Detect reports whether the provider can be used and its version.
	// It returns core.ErrNotFound, core.ErrNotSignedIn or core.ErrInvalidKey
	// when it cannot; the version may still be set when signed out.
	Detect(ctx context.Context) (version string, err error)
}

// Runner is a provider that can run a prompt. Its tool works in the current
// folder and writes the AI's answer to out exactly as the AI gives it.
type Runner interface {
	Run(ctx context.Context, prompt string, out io.Writer) error
}
