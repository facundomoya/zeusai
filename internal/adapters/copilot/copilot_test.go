package copilot

import (
	"slices"
	"strings"
	"testing"

	"zeusai/internal/core"
)

func TestModelChoices(t *testing.T) {
	help := "Settings:\r\n\r\n" +
		"  `logLevel`: how much to log\r\n    - \"info\"\r\n\r\n" +
		"  `model`: AI model to use for Copilot CLI\r\n    - \"claude-sonnet-5.5\"\r\n    - \"gpt-6.2-sol\"\r\n\r\n" +
		"  `contextTier`: context window tier\r\n    - \"default\"\r\n"

	got := modelChoices(help)

	if !slices.Equal(got, []string{"claude-sonnet-5.5", "gpt-6.2-sol"}) {
		t.Errorf("modelChoices = %v, want only the model setting's choices", got)
	}
}

func TestReadEvent(t *testing.T) {
	lines := []string{
		`{"type":"session.start","data":{"selectedModel":"auto"}}`,
		`{"type":"assistant.message_delta","data":{"deltaContent":"hi"}}`,
		`{"type":"assistant.message","data":{"content":"hi","outputTokens":5}}`,
		`{"type":"result","exitCode":0,"usage":{"premiumRequests":1}}`,
	}
	var out strings.Builder
	var usage core.Usage
	for _, l := range lines {
		usage = readEvent([]byte(l), &out, usage)
	}

	if out.String() != "hi\n" {
		t.Errorf("text = %q, want the answer", out.String())
	}
	if usage != (core.Usage{OutputTokens: 5, PremiumRequests: 1}) {
		t.Errorf("usage = %+v", usage)
	}
}

func TestReadEventShowsErrors(t *testing.T) {
	var out strings.Builder
	readEvent([]byte(`{"type":"session.error","data":{"errorType":"query","message":"Execution failed: Model \"x\" is not available."}}`), &out, core.Usage{})
	if out.String() != "Execution failed: Model \"x\" is not available.\n" {
		t.Errorf("text = %q, want the error message", out.String())
	}
}
