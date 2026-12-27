package antigravity

import (
	"cmp"
	"context"
	"encoding/json"
	"io"
	"strings"

	"zeusai/internal/adapters/cli"
	"zeusai/internal/core"
	"zeusai/internal/ports"
)

const (
	allowCommands = `{"permissions":{"allow":["command(*)"]}}`
	denyCommands  = `{"permissions":{"deny":["command(*)"]}}`
)

var (
	_ ports.Provider    = Provider{}
	_ ports.Runner      = Provider{}
	_ ports.FileReader  = Provider{}
	_ ports.ModelLister = Provider{}
)

type Provider struct{}

func (Provider) ID() string { return "antigravity" }

func (Provider) Name() string { return "Antigravity CLI" }

func (Provider) Website() string { return "antigravity.google" }

func (Provider) DefaultAccess() core.Access { return core.AccessFree }

func (Provider) Detect(ctx context.Context) (string, error) {
	if err := cli.SignedIn(ctx, "agy", "login", "--status"); err != nil {
		return "", err
	}
	return cli.Version(ctx, "agy", "--version")
}

func (Provider) Models(ctx context.Context) ([]string, error) {
	out, err := cli.Run(ctx, "agy", "models")
	if err != nil {
		return nil, err
	}
	var models []string
	for _, line := range strings.Split(out, "\n") {
		if id, _, ok := strings.Cut(line, "\t"); ok {
			models = append(models, strings.TrimSpace(id))
		}
	}
	return models, nil
}

func (Provider) Reads(core.FileKind) bool { return true }

func (Provider) Run(ctx context.Context, prompt, model string, opts core.RunOptions, out io.Writer) (core.Usage, error) {
	settings := denyCommands
	if opts.Commands {
		settings = allowCommands
	}
	args := []string{"-p", prompt, "--mode", "accept-edits", "--output-format", "stream-json", "--settings", settings}
	if model != "" {
		args = append(args, "--model", model)
	}
	args = append(args, cli.AddDirs(opts.Files)...)
	r := reader{out: out}
	err := cli.JSONLines(ctx, out, "", nil, r.read, "agy", args...)
	return r.usage, r.Err("agy", err)
}

type event struct {
	Event string `json:"event"`
	Step  struct {
		State     string `json:"state"`
		StepType  string `json:"step_type"`
		TextDelta string `json:"text_delta"`
		ToolName  string `json:"tool_name"`
		ToolInfo  struct {
			Parameters map[string]any `json:"parameters"`
		} `json:"tool_info"`
	} `json:"step_update"`
	Result struct {
		Status string `json:"status"`
		Error  string `json:"error"`
		Usage  struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	} `json:"result"`
}

type reader struct {
	out   io.Writer
	usage core.Usage
	cli.Outcome
}

func (r *reader) read(line []byte) {
	var e event
	if json.Unmarshal(line, &e) != nil {
		return
	}
	switch {
	case e.Event == "step_update" && e.Step.StepType == "agent_response":
		io.WriteString(r.out, e.Step.TextDelta)
	case e.Event == "step_update" && e.Step.StepType == "tool" && e.Step.State == "ACTIVE":
		cli.Activity(r.out, e.Step.ToolName, e.Step.ToolInfo.Parameters)
	case e.Event == "result":
		r.usage = core.Usage{InputTokens: e.Result.Usage.InputTokens, OutputTokens: e.Result.Usage.OutputTokens}
		if e.Result.Status != "SUCCESS" {
			r.Failure = cmp.Or(e.Result.Error, e.Result.Status)
		}
	}
}
