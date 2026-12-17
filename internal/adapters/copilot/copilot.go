package copilot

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

func (Provider) ID() string { return "copilot" }

func (Provider) Name() string { return "Copilot CLI" }

func (Provider) Website() string { return "docs.github.com/copilot" }

func (Provider) DefaultAccess() core.Access { return core.AccessSubscription }

func (Provider) Detect(ctx context.Context) (string, error) {
	return cli.Version(ctx, "copilot", "version")
}

func (Provider) Models(ctx context.Context) ([]string, error) {
	out, err := cli.Run(ctx, "copilot", "help", "config")
	if err != nil {
		return nil, err
	}
	return append([]string{"auto"}, modelChoices(out)...), nil
}

func modelChoices(help string) []string {
	var models []string
	inModel := false
	for _, line := range strings.Split(help, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "`model`:"):
			inModel = true
		case inModel && strings.HasPrefix(line, `- "`):
			models = append(models, strings.Trim(strings.TrimPrefix(line, "- "), `"`))
		case inModel:
			return models
		}
	}
	return models
}

func (Provider) Run(ctx context.Context, prompt, model string, out io.Writer) (core.Usage, error) {
	args := []string{"-p", prompt, "--allow-tool=write", "--output-format", "json"}
	if model != "" {
		args = append(args, "--model="+model)
	}
	r := reader{out: out}
	err := cli.JSONLines(ctx, out, "", r.read, "copilot", args...)
	return r.usage, r.Err("copilot", err)
}

type event struct {
	Type string `json:"type"`
	Data struct {
		DeltaContent string `json:"deltaContent"`
		Message      string `json:"message"`
		OutputTokens int    `json:"outputTokens"`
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
		io.WriteString(r.out, "\n")
		r.usage.OutputTokens += e.Data.OutputTokens
	case "session.error":
		r.Failure = e.Data.Message
	case "result":
		r.usage.PremiumRequests = e.Usage.PremiumRequests
	}
}
