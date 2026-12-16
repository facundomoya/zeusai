// Package opencode is the provider adapter for OpenCode, using only what the user configured in it.
package opencode

import (
	"context"
	"encoding/json"
	"io"
	"strings"

	"zeusai/internal/adapters/cli"
	"zeusai/internal/core"
	"zeusai/internal/ports"
)

var (
	_ ports.Provider    = Provider{}
	_ ports.Runner      = Provider{}
	_ ports.ModelLister = Provider{}
)

// Provider is the OpenCode adapter.
type Provider struct{}

func (Provider) ID() string { return "opencode" }

func (Provider) Name() string { return "OpenCode" }

func (Provider) Website() string { return "opencode.ai" }

func (Provider) DefaultAccess() core.Access { return core.AccessFree }

// Detect checks that opencode is installed.
func (Provider) Detect(ctx context.Context) (string, error) {
	return cli.Version(ctx, "opencode", "--version")
}

// Models lists what "opencode models" prints, one "provider/model" per line:
// OpenCode's own free models plus those of the providers the user signed in to.
func (Provider) Models(ctx context.Context) ([]string, error) {
	out, err := cli.Run(ctx, "opencode", "models")
	if err != nil {
		return nil, err
	}
	var models []string
	for _, line := range strings.Fields(out) {
		if strings.Contains(line, "/") {
			models = append(models, line)
		}
	}
	return models, nil
}

// Run runs the prompt with "opencode run". OpenCode allows edits by default,
// following the permissions the user set in it. It reads OpenCode's JSON
// events to show the answer and to count tokens.
func (Provider) Run(ctx context.Context, prompt, model string, out io.Writer) (core.Usage, error) {
	args := []string{"run", prompt, "--format", "json"}
	if model != "" {
		args = append(args, "-m", model)
	}
	var usage core.Usage
	err := cli.JSONLines(ctx, out, func(line []byte) { usage = readEvent(line, out, usage) }, "opencode", args...)
	return usage, err
}

// event is the part of OpenCode's JSON events that Zeus reads.
type event struct {
	Type string `json:"type"`
	Part struct {
		Text   string `json:"text"`
		Tokens struct {
			Input  int `json:"input"`
			Output int `json:"output"`
		} `json:"tokens"`
	} `json:"part"`
	Error struct {
		Data struct {
			Message string `json:"message"`
		} `json:"data"`
	} `json:"error"`
}

// readEvent writes the answer's text, or an error, to out and adds each step's tokens to usage.
func readEvent(line []byte, out io.Writer, usage core.Usage) core.Usage {
	var e event
	if json.Unmarshal(line, &e) != nil {
		return usage
	}
	switch e.Type {
	case "text":
		io.WriteString(out, e.Part.Text+"\n")
	case "error":
		io.WriteString(out, e.Error.Data.Message+"\n")
	case "step_finish":
		usage.InputTokens += e.Part.Tokens.Input
		usage.OutputTokens += e.Part.Tokens.Output
	}
	return usage
}
