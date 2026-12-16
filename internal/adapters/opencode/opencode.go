// Package opencode is the provider adapter for OpenCode, using only what the user configured in it.
package opencode

import (
	"context"
	"fmt"
	"regexp"

	"zeusai/internal/adapters/cli"
	"zeusai/internal/core"
	"zeusai/internal/ports"
)

var _ ports.Provider = Provider{}

// noCredentials matches the "0 credentials" line of "opencode auth list"
// without matching "10 credentials".
var noCredentials = regexp.MustCompile(`\b0 credentials\b`)

// Provider is the OpenCode adapter.
type Provider struct{}

// ID returns the provider key.
func (Provider) ID() string { return "opencode" }

// Name returns the name shown to the user.
func (Provider) Name() string { return "OpenCode" }

// Hint tells the user how to install and add a provider.
func (Provider) Hint() string {
	return "Install: see https://opencode.ai   Add a provider: opencode auth login"
}

// DefaultAccess is how this provider is usually paid for.
func (Provider) DefaultAccess() core.Access { return core.AccessUnknown }

// Detect checks that opencode is installed and has at least one provider configured.
func (Provider) Detect(ctx context.Context) (string, error) {
	version, err := cli.Version(ctx, "opencode", "--version")
	if err != nil {
		return "", err
	}
	out, err := cli.Run(ctx, "opencode", "auth", "list")
	if err != nil {
		return version, err
	}
	if noCredentials.MatchString(out) {
		return version, fmt.Errorf("opencode has no provider: %w", core.ErrNotSignedIn)
	}
	return version, nil
}
