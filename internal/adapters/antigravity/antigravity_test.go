package antigravity

import (
	"strings"
	"testing"
)

type activityLog struct {
	strings.Builder
	seen []string
}

func (l *activityLog) Activity(text string) { l.seen = append(l.seen, text) }

func TestReader(t *testing.T) {
	var out activityLog
	r := reader{out: &out}
	for _, l := range []string{
		`{"event":"init","init":{"model":"gemini-4-hydrogen-low"}}`,
		`{"event":"step_update","step_update":{"state":"DONE","step_type":"agent_response","usage":{"input_tokens":10012}}}`,
		`{"event":"step_update","step_update":{"state":"ACTIVE","step_type":"tool","tool_name":"read_file","tool_info":{"parameters":{"Path":"C:\\job\\saludo.py"}}}}`,
		`{"event":"step_update","step_update":{"state":"DONE","step_type":"tool","tool_name":"read_file","tool_info":{"parameters":{"Path":"C:\\job\\saludo.py"}}}}`,
		`{"event":"step_update","step_update":{"state":"ACTIVE","step_type":"tool","tool_name":"run_command","tool_info":{"parameters":{"CommandLine":"python --version"}}}}`,
		`{"event":"step_update","step_update":{"state":"ACTIVE","step_type":"agent_response","text_delta":"It returns "}}`,
		`{"event":"step_update","step_update":{"state":"DONE","step_type":"agent_response","text_delta":"Hola.\n"}}`,
		`{"event":"result","result":{"status":"SUCCESS","response":"It returns Hola.\n","usage":{"input_tokens":12526,"output_tokens":323}}}`,
	} {
		r.read([]byte(l))
	}
	if out.String() != "It returns Hola.\n" || r.Failure != "" {
		t.Errorf("text %q, failure %q", out.String(), r.Failure)
	}
	if strings.Join(out.seen, ", ") != "Reading saludo.py, Running python --version" {
		t.Errorf("activity = %v", out.seen)
	}
	if r.usage.InputTokens != 12526 || r.usage.OutputTokens != 323 {
		t.Errorf("usage = %+v", r.usage)
	}
}

func TestReaderFailure(t *testing.T) {
	r := reader{out: &strings.Builder{}}
	r.read([]byte(`{"event":"result","result":{"status":"ERROR","response":"","error":"invalid model selection"}}`))
	if r.Failure != "invalid model selection" {
		t.Errorf("failure = %q", r.Failure)
	}
}
