package copilot

import (
	"errors"
	"reflect"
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

func readAll(lines ...string) (reader, string) {
	var out strings.Builder
	r := reader{out: &out}
	for _, l := range lines {
		r.read([]byte(l))
	}
	return r, out.String()
}

func TestReader(t *testing.T) {
	r, text := readAll(
		`{"type":"session.start","data":{"selectedModel":"auto"}}`,
		`{"type":"assistant.message_delta","data":{"deltaContent":"hi"}}`,
		`{"type":"assistant.message","data":{"content":"hi","outputTokens":5}}`,
		`{"type":"result","exitCode":0,"usage":{"premiumRequests":1}}`,
	)
	if text != "hi\n" {
		t.Errorf("text = %q, want the answer", text)
	}
	if !reflect.DeepEqual(r.usage, core.Usage{OutputTokens: 5, PremiumRequests: 1}) {
		t.Errorf("usage = %+v", r.usage)
	}
}

func TestReaderFailure(t *testing.T) {
	r, text := readAll(`{"type":"session.error","data":{"errorType":"query","message":"Execution failed: Model \"x\" is not available."}}`)
	err := r.Err("copilot", errors.New("exit status 1"))
	if text != "" || err == nil || !strings.Contains(err.Error(), "is not available") {
		t.Errorf("text = %q, err = %v; want the message as the error", text, err)
	}
}
