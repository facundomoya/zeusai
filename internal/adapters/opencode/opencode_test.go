package opencode

import (
	"strings"
	"testing"

	"zeusai/internal/core"
)

func TestReadEvent(t *testing.T) {
	lines := []string{
		`{"type":"step_start","part":{"type":"step-start"}}`,
		`{"type":"text","part":{"type":"text","text":"hi"}}`,
		`{"type":"step_finish","part":{"type":"step-finish","tokens":{"total":6610,"input":6573,"output":12}}}`,
		`{"type":"step_finish","part":{"type":"step-finish","tokens":{"input":100,"output":3}}}`,
	}
	var out strings.Builder
	var usage core.Usage
	for _, l := range lines {
		usage = readEvent([]byte(l), &out, usage)
	}

	if out.String() != "hi\n" {
		t.Errorf("text = %q, want the answer", out.String())
	}
	if usage != (core.Usage{InputTokens: 6673, OutputTokens: 15}) {
		t.Errorf("usage = %+v, want every step added up", usage)
	}
}

func TestReadEventShowsErrors(t *testing.T) {
	var out strings.Builder
	readEvent([]byte(`{"type":"error","error":{"name":"UnknownError","data":{"message":"Unexpected server error."}}}`), &out, core.Usage{})
	if out.String() != "Unexpected server error.\n" {
		t.Errorf("text = %q, want the error message", out.String())
	}
}
