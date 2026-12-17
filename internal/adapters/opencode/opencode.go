package opencode

import (
	"context"
	"encoding/json"
	"io"
	"strings"

	"zeusai/internal/adapters/cli"
	"zeusai/internal/core"
	"zeusai/internal/ports"
)

var (
	_ ports.Provider    = Provider{}
	_ ports.Runner      = Provider{}
	_ ports.ModelLister = Provider{}
)

type Provider struct{}

func (Provider) ID() string { return "opencode" }

func (Provider) Name() string { return "OpenCode" }

func (Provider) Website() string { return "opencode.ai" }

func (Provider) DefaultAccess() core.Access { return core.AccessFree }

func (Provider) Detect(ctx context.Context) (string, error) {
	return cli.Version(ctx, "opencode", "--version")
}

func (Provider) Models(ctx context.Context) ([]string, error) {
	out, err := cli.Run(ctx, "opencode", "models")
	if err != nil {
		return nil, err
	}
	var models []string
	for _, line := range strings.Fields(out) {
		if strings.Contains(line, "/") {
			models = append(models, line)
		}
	}
	return models, nil
}

func (Provider) Run(ctx context.Context, prompt, model string, commands bool, out io.Writer) (core.Usage, error) {
	args := []string{"run", "--format", "json"}
	if model != "" {
		args = append(args, "-m", model)
	}
	var env []string
	if !commands {
		env = []string{`OPENCODE_CONFIG_CONTENT={"permission":{"bash":"deny"}}`}
	}
	r := reader{out: out}
	err := cli.JSONLines(ctx, out, prompt, env, r.read, "opencode", args...)
	return r.usage, r.Err("opencode", err)
}

type event struct {
	Type string `json:"type"`
	Part struct {
		Text  string `json:"text"`
		Tool  string `json:"tool"`
		State struct {
			Input map[string]any `json:"input"`
		} `json:"state"`
		Tokens struct {
			Input  int `json:"input"`
			Output int `json:"output"`
		} `json:"tokens"`
	} `json:"part"`
	Error struct {
		Data struct {
			Message string `json:"message"`
		} `json:"data"`
	} `json:"error"`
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
	switch e.Type {
	case "text":
		io.WriteString(r.out, e.Part.Text+"\n")
	case "tool_use":
		cli.Activity(r.out, e.Part.Tool, e.Part.State.Input)
	case "error":
		r.Failure = e.Error.Data.Message
	case "step_finish":
		r.usage.InputTokens += e.Part.Tokens.Input
		r.usage.OutputTokens += e.Part.Tokens.Output
	}
}
