package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"zeusai/internal/core"
)

func Run(ctx context.Context, name string, args ...string) (string, error) {
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout = &out
	cmd.Stderr = &out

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

func JSONLines(ctx context.Context, out io.Writer, input string, env []string, handle func(event []byte), name string, args ...string) error {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stderr = &stderr
	if env != nil {
		cmd.Env = append(os.Environ(), env...)
	}
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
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
	lines.Buffer(nil, 16<<20)
	for lines.Scan() {
		if line := lines.Bytes(); json.Valid(line) {
			handle(line)
		} else {
			fmt.Fprintf(out, "%s\n", line)
		}
	}
	if err := cmd.Wait(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return fmt.Errorf("%s: %s: %w", name, msg, err)
		}
		return fmt.Errorf("%s: %w", name, err)
	}
	return lines.Err()
}

type Outcome struct {
	Failure string
	Limited bool
	ResetAt time.Time
}

func (o Outcome) Err(name string, runErr error) error {
	switch {
	case o.Limited:
		return fmt.Errorf("%s: %w", name, core.LimitError{ResetAt: o.ResetAt})
	case o.Failure != "":
		return fmt.Errorf("%s: %s", name, o.Failure)
	}
	return runErr
}

func SignedIn(ctx context.Context, name string, args ...string) error {
	_, err := Run(ctx, name, args...)
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return fmt.Errorf("%s: %w", name, core.ErrNotSignedIn)
	}
	return err
}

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
