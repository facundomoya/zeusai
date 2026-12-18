package claude

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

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
		`{"type":"system","subtype":"init"}`,
		`{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hi"}}}`,
		`{"type":"stream_event","event":{"type":"message_stop"}}`,
		`{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","resetsAt":1797438600}}`,
		`{"type":"result","usage":{"input_tokens":2,"cache_creation_input_tokens":10477,"cache_read_input_tokens":27642,"output_tokens":4}}`,
	)
	if text != "hi\n" || r.Err("claude", nil) != nil {
		t.Errorf("text = %q, err = %v; want the answer and no error", text, r.Err("claude", nil))
	}
	if !reflect.DeepEqual(r.usage, core.Usage{InputTokens: 38121, OutputTokens: 4}) {
		t.Errorf("usage = %+v, want input with cache counted", r.usage)
	}
}

func TestReaderFailure(t *testing.T) {
	r, text := readAll(`{"type":"result","is_error":true,"result":"There's an issue with the selected model."}`)
	err := r.Err("claude", errors.New("exit status 1"))
	if text != "" || err == nil || !strings.Contains(err.Error(), "issue with the selected model") {
		t.Errorf("text = %q, err = %v; want the message as the error, not as the answer", text, err)
	}
}

func TestReaderLimit(t *testing.T) {
	r, _ := readAll(`{"type":"rate_limit_event","rate_limit_info":{"status":"rejected","resetsAt":1797438600}}`)
	var limit core.LimitError
	err := r.Err("claude", errors.New("exit status 1"))
	if !errors.As(err, &limit) || !errors.Is(err, core.ErrLimitReached) || !limit.ResetAt.Equal(time.Unix(1797438600, 0)) {
		t.Errorf("err = %v, want a limit error with its reset time", err)
	}
}

func TestReaderPlanWindows(t *testing.T) {
	r, _ := readAll(
		`{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","resetsAt":1797438600,"unifiedWindows":{"seven_day":{"utilization":0.18,"resetsAt":1797534000},"five_hour":{"utilization":0.66,"resetsAt":1797438600}}}}`,
		`{"type":"result","usage":{"input_tokens":2,"output_tokens":4}}`,
	)
	want := []core.PlanWindow{
		{Provider: "claude", Name: "5-hour", Used: 0.66, ResetAt: time.Unix(1797438600, 0)},
		{Provider: "claude", Name: "weekly", Used: 0.18, ResetAt: time.Unix(1797534000, 0)},
	}
	if r.Limited || len(r.usage.Windows) != 2 || r.usage.Windows[0] != want[0] || r.usage.Windows[1] != want[1] {
		t.Errorf("windows = %+v, limited %v; want %+v", r.usage.Windows, r.Limited, want)
	}
}

func TestReaderSkipsToolOnlyMessages(t *testing.T) {
	_, text := readAll(
		`{"type":"stream_event","event":{"type":"message_stop"}}`,
		`{"type":"stream_event","event":{"type":"message_stop"}}`,
		`{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"done"}}}`,
		`{"type":"stream_event","event":{"type":"message_stop"}}`,
	)
	if text != "done\n" {
		t.Errorf("text = %q, want no empty lines for messages that only used tools", text)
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
	for _, l := range []string{`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Read","input":{"file_path":"C:\\job\\saludo.py"}},{"type":"tool_use","name":"PowerShell","input":{"command":"python --version"}}]}}`} {
		r.read([]byte(l))
	}
	if strings.Join(out.seen, ", ") != "Reading saludo.py, Running python --version" || out.Len() != 0 {
		t.Errorf("activity = %v, text %q; want what the AI did, apart from its answer", out.seen, out.String())
	}
}
