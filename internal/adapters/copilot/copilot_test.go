package copilot

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"zeusai/internal/core"
)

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

func TestReaderSkipsToolOnlyMessages(t *testing.T) {
	_, text := readAll(
		`{"type":"assistant.message","data":{"content":"","outputTokens":30}}`,
		`{"type":"assistant.message_delta","data":{"deltaContent":"done"}}`,
		`{"type":"assistant.message","data":{"content":"done","outputTokens":5}}`,
	)
	if text != "done\n" {
		t.Errorf("text = %q, want no empty lines for messages that only used tools", text)
	}
}
