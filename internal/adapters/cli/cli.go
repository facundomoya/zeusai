// Package cli holds what every CLI-based provider adapter needs to run its tool.
package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"

	"zeusai/internal/core"
)

// Run runs a command and returns its trimmed output.
// A missing program returns core.ErrNotFound; a non-zero exit returns a wrapped *exec.ExitError.
func Run(ctx context.Context, name string, args ...string) (string, error) {
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout = &out
	cmd.Stderr = &out
	// npm installs tools as .cmd wrappers; if a child process keeps the output
	// open after a timeout, stop waiting for it instead of hanging.
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	if errors.Is(err, exec.ErrNotFound) {
		return "", fmt.Errorf("%s: %w", name, core.ErrNotFound)
	}
	if err != nil {
		return strings.TrimSpace(out.String()), fmt.Errorf("%s: %w", name, err)
	}
	return strings.TrimSpace(out.String()), nil
}

// Stream runs a command and writes its output to out as it comes.
// The command gets no input, so a tool that asks a question fails instead of waiting.
// A missing program returns core.ErrNotFound; a non-zero exit returns a wrapped *exec.ExitError.
func Stream(ctx context.Context, out io.Writer, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout = out
	cmd.Stderr = out
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	if errors.Is(err, exec.ErrNotFound) {
		return fmt.Errorf("%s: %w", name, core.ErrNotFound)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// JSONLines runs a command that prints one JSON event per line and passes each
// event to handle as it comes. Lines that are not JSON, such as error messages,
// and everything on stderr go to out as they are.
// Errors are those of Stream.
func JSONLines(ctx context.Context, out io.Writer, handle func(event []byte), name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stderr = out
	cmd.WaitDelay = time.Second
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return fmt.Errorf("%s: %w", name, core.ErrNotFound)
		}
		return fmt.Errorf("%s: %w", name, err)
	}
	lines := bufio.NewScanner(stdout)
	lines.Buffer(nil, 16<<20) // one event can carry a whole file
	for lines.Scan() {
		if line := lines.Bytes(); json.Valid(line) {
			handle(line)
		} else {
			fmt.Fprintf(out, "%s\n", line)
		}
	}
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return lines.Err()
}

// SignedIn runs a status command that exits with 0 only when the user is signed in.
// A non-zero exit returns core.ErrNotSignedIn.
func SignedIn(ctx context.Context, name string, args ...string) error {
	_, err := Run(ctx, name, args...)
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return fmt.Errorf("%s: %w", name, core.ErrNotSignedIn)
	}
	return err
}

// Version runs a version command and returns the first line of its output.
// A program that exists but fails (for example an editor shim standing in for
// a tool that is not installed) counts as not found.
func Version(ctx context.Context, name string, args ...string) (string, error) {
	out, err := Run(ctx, name, args...)
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return "", fmt.Errorf("%s does not work: %w", name, core.ErrNotFound)
	}
	if err != nil {
		return "", err
	}
	first, _, _ := strings.Cut(out, "\n")
	return strings.TrimSpace(first), nil
}
