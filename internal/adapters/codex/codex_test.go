package codex

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"zeusai/internal/core"
)

type activity struct {
	strings.Builder
	seen []string
}

func (a *activity) Activity(text string) { a.seen = append(a.seen, text) }

func readAll(lines ...string) (reader, *activity) {
	out := &activity{}
	r := reader{out: out}
	for _, l := range lines {
		r.read([]byte(l))
	}
	return r, out
}

func TestReader(t *testing.T) {
	r, out := readAll(
		`{"type":"thread.started","thread_id":"01a2"}`,
		`{"type":"turn.started"}`,
		`{"type":"item.completed","item":{"id":"item_0","type":"agent_message","text":"I'll inspect calc.py.","phase":"commentary"}}`,
		`{"type":"item.started","item":{"id":"item_2","type":"command_execution","command":"\"C:\\\\Users\\\\ana\\\\pwsh.exe\" -Command 'Get-Content calc.py'","status":"in_progress"}}`,
		`{"type":"item.completed","item":{"id":"item_1","type":"error","message":"Model metadata not found.","severity":"warning"}}`,
		`{"type":"item.completed","item":{"id":"item_3","type":"agent_message","text":"OK","phase":"final_answer"}}`,
		`{"type":"turn.completed","usage":{"input_tokens":11404,"cached_input_tokens":9216,"output_tokens":5}}`,
	)
	if out.String() != "I'll inspect calc.py.\nOK\n" {
		t.Errorf("text = %q, want every message", out.String())
	}
	if !reflect.DeepEqual(out.seen, []string{"Running Get-Content calc.py"}) {
		t.Errorf("activity = %q, want the command without the shell", out.seen)
	}
	if !reflect.DeepEqual(r.usage, core.Usage{InputTokens: 11404, OutputTokens: 5}) || r.Failure != "" {
		t.Errorf("usage = %+v, failure %q", r.usage, r.Failure)
	}
}

func TestReaderFailure(t *testing.T) {
	r, out := readAll(
		`{"type":"error","message":"The 'gpt-6.2-sol' model is not supported when using Codex with a ChatGPT account."}`,
		`{"type":"turn.failed","error":{"message":"The 'gpt-6.2-sol' model is not supported when using Codex with a ChatGPT account."}}`,
	)
	err := r.Err("codex", errors.New("exit status 1"))
	if out.String() != "" || err == nil || !strings.Contains(err.Error(), "not supported when using Codex with a ChatGPT account") {
		t.Errorf("text = %q, err = %v; want the message as the error", out.String(), err)
	}
}

func TestPermissions(t *testing.T) {
	for _, tt := range []struct {
		opts   core.RunOptions
		system string
		want   string
	}{
		{core.RunOptions{}, "linux", `--sandbox read-only -c approval_policy="never"`},
		{core.RunOptions{Edits: true}, "linux", `--sandbox workspace-write -c approval_policy="never"`},
		{core.RunOptions{Edits: true, Commands: true}, "windows", `--sandbox workspace-write -c approval_policy="never" -c windows.sandbox="mxc"`},
	} {
		if got := strings.Join(permissions(tt.opts, tt.system), " "); got != tt.want {
			t.Errorf("%+v on %s = %s, want %s", tt.opts, tt.system, got, tt.want)
		}
	}
}
