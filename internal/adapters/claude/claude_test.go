package claude

import (
	"strings"
	"testing"

	"zeusai/internal/core"
)

func TestReadEvent(t *testing.T) {
	lines := []string{
		`{"type":"system","subtype":"init"}`,
		`{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hi"}}}`,
		`{"type":"stream_event","event":{"type":"message_stop"}}`,
		`{"type":"result","usage":{"input_tokens":2,"cache_creation_input_tokens":10477,"cache_read_input_tokens":27642,"output_tokens":4}}`,
	}
	var out strings.Builder
	var usage core.Usage
	for _, l := range lines {
		usage = readEvent([]byte(l), &out, usage)
	}

	if out.String() != "hi\n" {
		t.Errorf("text = %q, want the answer", out.String())
	}
	if usage != (core.Usage{InputTokens: 38121, OutputTokens: 4}) {
		t.Errorf("usage = %+v, want input with cache counted", usage)
	}
}

func TestReadEventShowsErrors(t *testing.T) {
	var out strings.Builder
	readEvent([]byte(`{"type":"result","is_error":true,"result":"There's an issue with the selected model."}`), &out, core.Usage{})
	if out.String() != "There's an issue with the selected model.\n" {
		t.Errorf("text = %q, want the error message", out.String())
	}
}
