// Package claude is the provider adapter for Claude Code (claude -p).
package claude

import (
	"context"
	"encoding/json"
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

func (Provider) ID() string { return "claude" }

func (Provider) Name() string { return "Claude Code" }

func (Provider) Website() string { return "code.claude.com" }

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

// Run runs the prompt with "claude -p", allowed to edit files. It reads
// Claude Code's stream of events to show the answer as it comes and to count tokens.
func (Provider) Run(ctx context.Context, prompt, model string, out io.Writer) (core.Usage, error) {
	args := []string{"-p", prompt, "--permission-mode", "acceptEdits",
		"--output-format", "stream-json", "--verbose", "--include-partial-messages"}
	if model != "" {
		args = append(args, "--model", model)
	}
	var usage core.Usage
	err := cli.JSONLines(ctx, out, func(line []byte) { usage = readEvent(line, out, usage) }, "claude", args...)
	return usage, err
}

// event is the part of Claude Code's stream events that Zeus reads.
type event struct {
	Type  string `json:"type"`
	Event struct {
		Type  string `json:"type"`
		Delta struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"delta"`
	} `json:"event"`
	IsError bool   `json:"is_error"`
	Result  string `json:"result"` // the whole answer, or the error message
	Usage   struct {
		Input         int `json:"input_tokens"`
		CacheCreation int `json:"cache_creation_input_tokens"`
		CacheRead     int `json:"cache_read_input_tokens"`
		Output        int `json:"output_tokens"`
	} `json:"usage"`
}

// readEvent writes the answer's text, or the error, to out and returns the
// usage, which the last event, the result, reports for the whole task.
func readEvent(line []byte, out io.Writer, usage core.Usage) core.Usage {
	var e event
	if json.Unmarshal(line, &e) != nil {
		return usage
	}
	switch {
	case e.Type == "stream_event" && e.Event.Type == "content_block_delta" && e.Event.Delta.Type == "text_delta":
		io.WriteString(out, e.Event.Delta.Text)
	case e.Type == "stream_event" && e.Event.Type == "message_stop":
		io.WriteString(out, "\n") // the answer can come in several messages, between tool uses
	case e.Type == "result":
		if e.IsError {
			io.WriteString(out, e.Result+"\n")
		}
		u := e.Usage
		usage = core.Usage{InputTokens: u.Input + u.CacheCreation + u.CacheRead, OutputTokens: u.Output}
	}
	return usage
}
