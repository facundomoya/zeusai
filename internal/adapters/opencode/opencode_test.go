package opencode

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
		`{"type":"step_start","part":{"type":"step-start"}}`,
		`{"type":"text","part":{"type":"text","text":"hi"}}`,
		`{"type":"step_finish","part":{"type":"step-finish","tokens":{"total":6610,"input":6573,"output":12}}}`,
		`{"type":"step_finish","part":{"type":"step-finish","tokens":{"input":100,"output":3}}}`,
	)
	if text != "hi\n" {
		t.Errorf("text = %q, want the answer", text)
	}
	if !reflect.DeepEqual(r.usage, core.Usage{InputTokens: 6673, OutputTokens: 15}) {
		t.Errorf("usage = %+v, want every step added up", r.usage)
	}
}

func TestReaderFailure(t *testing.T) {
	r, text := readAll(`{"type":"error","error":{"name":"UnknownError","data":{"message":"Unexpected server error."}}}`)
	err := r.Err("opencode", errors.New("exit status 1"))
	if text != "" || err == nil || err.Error() != "opencode: Unexpected server error." {
		t.Errorf("text = %q, err = %v; want the message as the error", text, err)
	}
}

type activityLog struct {
	strings.Builder
	seen []string
}

func (l *activityLog) Activity(text string) { l.seen = append(l.seen, text) }

func TestReaderReportsActivity(t *testing.T) {
	var out activityLog
	r := reader{out: &out}
	for _, l := range []string{`{"type":"tool_use","part":{"tool":"read","state":{"input":{"filePath":"C:\\job\\saludo.py"},"status":"completed"}}}`, `{"type":"tool_use","part":{"tool":"bash","state":{"input":{"command":"python --version"}}}}`} {
		r.read([]byte(l))
	}
	if strings.Join(out.seen, ", ") != "Reading saludo.py, Running python --version" || out.Len() != 0 {
		t.Errorf("activity = %v, text %q; want what the AI did, apart from its answer", out.seen, out.String())
	}
}
