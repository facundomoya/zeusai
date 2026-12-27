package claude

import (
	"cmp"
	"context"
	"encoding/json"
	"io"
	"maps"
	"slices"
	"time"

	"zeusai/internal/adapters/cli"
	"zeusai/internal/core"
	"zeusai/internal/ports"
)

var (
	_ ports.Provider   = Provider{}
	_ ports.Runner     = Provider{}
	_ ports.FileReader = Provider{}
)

type Provider struct{}

func (Provider) ID() string { return "claude" }

func (Provider) Name() string { return "Claude Code" }

func (Provider) Website() string { return "code.claude.com" }

func (Provider) DefaultAccess() core.Access { return core.AccessSubscription }

func (Provider) Detect(ctx context.Context) (string, error) {
	version, err := cli.Version(ctx, "claude", "--version")
	if err != nil {
		return "", err
	}
	return version, cli.SignedIn(ctx, "claude", "auth", "status")
}

func (Provider) Reads(core.FileKind) bool { return true }

func (Provider) Run(ctx context.Context, prompt, model string, opts core.RunOptions, out io.Writer) (core.Usage, error) {
	args := []string{"-p", "--permission-mode", "acceptEdits",
		"--output-format", "stream-json", "--verbose", "--include-partial-messages"}
	if model != "" {
		args = append(args, "--model", model)
	}
	if opts.Commands {
		args = append(args, "--allowedTools", "Bash")
	}
	args = append(args, cli.AddDirs(opts.Files)...)
	r := reader{out: out}
	err := cli.JSONLines(ctx, out, prompt, nil, r.read, "claude", args...)
	return r.usage, r.Err("claude", err)
}

type event struct {
	Type    string `json:"type"`
	Message struct {
		Content []struct {
			Type  string         `json:"type"`
			Name  string         `json:"name"`
			Input map[string]any `json:"input"`
		} `json:"content"`
	} `json:"message"`
	Event struct {
		Type  string `json:"type"`
		Delta struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"delta"`
	} `json:"event"`
	RateLimit struct {
		Status   string `json:"status"`
		ResetsAt int64  `json:"resetsAt"`
		Windows  map[string]struct {
			Utilization float64 `json:"utilization"`
			ResetsAt    int64   `json:"resetsAt"`
		} `json:"unifiedWindows"`
	} `json:"rate_limit_info"`
	IsError bool   `json:"is_error"`
	Result  string `json:"result"`
	Usage   struct {
		Input         int `json:"input_tokens"`
		CacheCreation int `json:"cache_creation_input_tokens"`
		CacheRead     int `json:"cache_read_input_tokens"`
		Output        int `json:"output_tokens"`
	} `json:"usage"`
}

var windowNames = map[string]string{"five_hour": "5-hour", "seven_day": "weekly"}

type reader struct {
	out     io.Writer
	usage   core.Usage
	windows []core.PlanWindow
	wrote   bool
	cli.Outcome
}

func (r *reader) read(line []byte) {
	var e event
	if json.Unmarshal(line, &e) != nil {
		return
	}
	switch {
	case e.Type == "stream_event" && e.Event.Type == "content_block_delta" && e.Event.Delta.Type == "text_delta":
		io.WriteString(r.out, e.Event.Delta.Text)
		r.wrote = true
	case e.Type == "stream_event" && e.Event.Type == "message_stop" && r.wrote:
		io.WriteString(r.out, "\n")
		r.wrote = false
	case e.Type == "assistant":
		for _, c := range e.Message.Content {
			if c.Type == "tool_use" {
				cli.Activity(r.out, c.Name, c.Input)
			}
		}
	case e.Type == "rate_limit_event":
		r.Limited, r.ResetAt = e.RateLimit.Status == "rejected", time.Unix(e.RateLimit.ResetsAt, 0)
		r.windows = nil
		for _, name := range slices.Sorted(maps.Keys(e.RateLimit.Windows)) {
			w := e.RateLimit.Windows[name]
			r.windows = append(r.windows, core.PlanWindow{Provider: "claude", Name: cmp.Or(windowNames[name], name), Used: w.Utilization, ResetAt: time.Unix(w.ResetsAt, 0)})
		}
	case e.Type == "result":
		if e.IsError {
			r.Failure = e.Result
		}
		u := e.Usage
		r.usage = core.Usage{InputTokens: u.Input + u.CacheCreation + u.CacheRead, OutputTokens: u.Output, Windows: r.windows}
	}
}
