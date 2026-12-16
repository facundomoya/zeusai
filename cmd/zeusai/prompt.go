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

// promptLoop reads one prompt per line and runs it, until "exit" or the end of input.
func promptLoop(ctx context.Context, in io.Reader, out io.Writer, p ports.Provider, runner ports.Runner) {
	lines := bufio.NewScanner(in)
	for ctx.Err() == nil { // Ctrl+C stops the loop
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
		fmt.Fprintf(out, "\n Running with %s...\n\n", p.Name())
		if err := runner.Run(ctx, prompt, out); err != nil {
			fmt.Fprintln(out, ui.Error(err.Error()))
		}
	}
}
