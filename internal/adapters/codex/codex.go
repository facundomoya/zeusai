package codex

import (
	"context"
	"encoding/json"
	"io"
	"runtime"
	"strings"

	"zeusai/internal/adapters/cli"
	"zeusai/internal/core"
	"zeusai/internal/ports"
)

var (
	_ ports.Provider   = Provider{}
	_ ports.Runner     = Provider{}
	_ ports.FileReader = Provider{}
	_ ports.Noted      = Provider{}
)

type Provider struct{}

func (Provider) ID() string { return "codex" }

func (Provider) Name() string { return "Codex CLI" }

func (Provider) Website() string { return "learn.chatgpt.com/docs/codex/cli" }

func (Provider) DefaultAccess() core.Access { return core.AccessSubscription }

func (Provider) Detect(ctx context.Context) (string, error) {
	version, err := cli.Version(ctx, "codex", "--version")
	if err != nil {
		return "", err
	}
	return version, cli.SignedIn(ctx, "codex", "login", "status")
}

func (Provider) Reads(kind core.FileKind) bool { return kind != core.FilePDF }

func (Provider) Note() string {
	if runtime.GOOS != "windows" {
		return ""
	}
	return "on Windows it needs an up to date Windows and Codex to read and edit files"
}

func (Provider) Run(ctx context.Context, prompt, model string, opts core.RunOptions, out io.Writer) (core.Usage, error) {
	args := append([]string{"exec", "--json", "--skip-git-repo-check"}, permissions(opts, runtime.GOOS)...)
	if model != "" {
		args = append(args, "-m", model)
	}
	for _, f := range opts.Files {
		if core.KindOf(f) == core.FileImage {
			args = append(args, "-i", f)
		}
	}
	args = append(append(args, cli.AddDirs(opts.Files)...), "-")
	r := reader{out: out}
	err := cli.JSONLines(ctx, out, prompt, nil, r.read, "codex", args...)
	return r.usage, r.Err("codex", err)
}

func permissions(opts core.RunOptions, system string) []string {
	sandbox := "read-only"
	if opts.Edits {
		sandbox = "workspace-write"
	}
	args := []string{"--sandbox", sandbox, "-c", `approval_policy="never"`}
	if system == "windows" {
		args = append(args, "-c", `windows.sandbox="mxc"`)
	}
	return args
}

type event struct {
	Type string `json:"type"`
	Item struct {
		Type    string `json:"type"`
		Text    string `json:"text"`
		Command string `json:"command"`
	} `json:"item"`
	Usage struct {
		Input  int `json:"input_tokens"`
		Output int `json:"output_tokens"`
	} `json:"usage"`
	Message string `json:"message"`
	Error   struct {
		Message string `json:"message"`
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
	switch {
	case e.Type == "item.completed" && e.Item.Type == "agent_message":
		io.WriteString(r.out, e.Item.Text+"\n")
	case e.Type == "item.started" && e.Item.Type == "command_execution":
		cli.Activity(r.out, "shell", map[string]any{"command": command(e.Item.Command)})
	case e.Type == "turn.completed":
		r.usage.InputTokens += e.Usage.Input
		r.usage.OutputTokens += e.Usage.Output
	case e.Type == "turn.failed":
		r.Failure = e.Error.Message
	case e.Type == "error":
		r.Failure = e.Message
	}
}

func command(line string) string {
	if _, after, ok := strings.Cut(line, " -Command "); ok {
		return strings.Trim(after, `'"`)
	}
	return line
}
