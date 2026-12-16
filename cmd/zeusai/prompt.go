package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"

	"zeusai/internal/core"
	"zeusai/internal/detector"
	"zeusai/internal/ports"
	"zeusai/internal/ui"
)

// pickRunner returns the first enabled, ready provider that can run prompts.
// It stands in for the router until phase 4.
// results and providers are in the same order, as the detector returns them.
func pickRunner(cfg core.Config, providers []ports.Provider, results []detector.Result) (ports.Provider, ports.Runner, bool) {
	for i, p := range providers {
		runner, ok := p.(ports.Runner)
		if ok && cfg.Providers[p.ID()].Enabled && results[i].State.Status == core.StatusReady {
			return p, runner, true
		}
	}
	return nil, nil, false
}

// runFunc runs one prompt and writes the answer to out.
type runFunc func(ctx context.Context, prompt string, out io.Writer) error

// promptLoop reads one prompt per line and runs it with the provider, until
// "exit", the end of input or Ctrl+C. Zeus's loading bar shows until the answer starts.
func promptLoop(ctx context.Context, in io.Reader, out io.Writer, p ports.Provider, run runFunc) {
	lines := bufio.NewScanner(in)
	for ctx.Err() == nil {
		fmt.Fprint(out, "\n > ")
		if !lines.Scan() {
			fmt.Fprintln(out)
			return
		}
		prompt := strings.TrimSpace(lines.Text())
		switch prompt {
		case "":
			continue
		case "exit":
			return
		}
		fmt.Fprintf(out, "\n%s\n\n", ui.AnswerHeader(p.Name(), ""))
		loading := ui.StartLoading(out)
		err := run(ctx, prompt, loading)
		loading.Stop()
		if err != nil {
			fmt.Fprintln(out, ui.Error(err.Error()))
		}
	}
}
