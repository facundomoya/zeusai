// Package copilot is the provider adapter for GitHub Copilot CLI (copilot -p).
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

// Provider is the Copilot CLI adapter.
type Provider struct{}

func (Provider) ID() string { return "copilot" }

func (Provider) Name() string { return "Copilot CLI" }

func (Provider) Website() string { return "docs.github.com/copilot" }

func (Provider) DefaultAccess() core.Access { return core.AccessSubscription }

// Detect checks that copilot is installed.
// Copilot CLI has no documented sign-in check, and Zeus never reads another
// tool's credentials, so a signed-out user is found when a task first runs.
func (Provider) Detect(ctx context.Context) (string, error) {
	return cli.Version(ctx, "copilot", "version")
}

// Models returns "auto", where Copilot picks a model the user's plan includes,
// and then every model Copilot supports, as "copilot help config" lists them
// under the model setting. Copilot cannot say which of them the plan includes:
// one that is not fails with Copilot's own message.
func (Provider) Models(ctx context.Context) ([]string, error) {
	out, err := cli.Run(ctx, "copilot", "help", "config")
	if err != nil {
		return nil, err
	}
	return append([]string{"auto"}, modelChoices(out)...), nil
}

// modelChoices reads the quoted choices listed under the "`model`:" setting.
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

// Run runs the prompt with "copilot -p", allowed to write files but not to run
// shell commands. It reads Copilot's JSON events to show the answer as it
// comes and to count output tokens and premium requests; Copilot does not
// report input tokens.
func (Provider) Run(ctx context.Context, prompt, model string, out io.Writer) (core.Usage, error) {
	args := []string{"-p", prompt, "--allow-tool=write", "--output-format", "json"}
	if model != "" {
		args = append(args, "--model="+model)
	}
	var usage core.Usage
	err := cli.JSONLines(ctx, out, func(line []byte) { usage = readEvent(line, out, usage) }, "copilot", args...)
	return usage, err
}

// event is the part of Copilot's JSON events that Zeus reads.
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

// readEvent writes the answer's text, or an error, to out and adds what the
// event reports to usage.
func readEvent(line []byte, out io.Writer, usage core.Usage) core.Usage {
	var e event
	if json.Unmarshal(line, &e) != nil {
		return usage
	}
	switch e.Type {
	case "assistant.message_delta":
		io.WriteString(out, e.Data.DeltaContent)
	case "assistant.message": // one per message; the answer can come in several, between tool uses
		io.WriteString(out, "\n")
		usage.OutputTokens += e.Data.OutputTokens
	case "session.error":
		io.WriteString(out, e.Data.Message+"\n")
	case "result":
		usage.PremiumRequests = e.Usage.PremiumRequests
	}
	return usage
}
