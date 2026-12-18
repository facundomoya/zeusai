package copilot

import (
	"context"
	"encoding/json"
	"io"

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

func (Provider) ID() string { return "copilot" }

func (Provider) Name() string { return "Copilot CLI" }

func (Provider) Website() string { return "docs.github.com/copilot" }

func (Provider) DefaultAccess() core.Access { return core.AccessSubscription }

func (Provider) Detect(ctx context.Context) (string, error) {
	return cli.Version(ctx, "copilot", "version")
}

func (Provider) Reads(core.FileKind) bool { return true }

func (Provider) Run(ctx context.Context, prompt, model string, opts core.RunOptions, out io.Writer) (core.Usage, error) {
	args := []string{"-p", prompt, "--allow-tool=write", "--output-format", "json"}
	if model != "" {
		args = append(args, "--model="+model)
	}
	if opts.Commands {
		args = append(args, "--allow-tool=shell")
	}
	var text []string
	for _, f := range opts.Files {
		if core.KindOf(f) == core.FileText {
			text = append(text, f)
		} else {
			args = append(args, "--attachment", f)
		}
	}
	args = append(args, cli.AddDirs(text)...)
	r := reader{out: out}
	err := cli.JSONLines(ctx, out, "", nil, r.read, "copilot", args...)
	return r.usage, r.Err("copilot", err)
}

type event struct {
	Type string `json:"type"`
	Data struct {
		DeltaContent string         `json:"deltaContent"`
		ToolName     string         `json:"toolName"`
		Arguments    map[string]any `json:"arguments"`
		Content      string         `json:"content"`
		Message      string         `json:"message"`
		OutputTokens int            `json:"outputTokens"`
	} `json:"data"`
	Usage struct {
		PremiumRequests int `json:"premiumRequests"`
	} `json:"usage"`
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
	case "assistant.message_delta":
		io.WriteString(r.out, e.Data.DeltaContent)
	case "assistant.message":
		if e.Data.Content != "" {
			io.WriteString(r.out, "\n")
		}
		r.usage.OutputTokens += e.Data.OutputTokens
	case "tool.execution_start":
		cli.Activity(r.out, e.Data.ToolName, e.Data.Arguments)
	case "session.error":
		r.Failure = e.Data.Message
	case "result":
		r.usage.PremiumRequests = e.Usage.PremiumRequests
	}
}
