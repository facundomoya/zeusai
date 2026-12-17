package ports

import (
	"context"
	"io"

	"zeusai/internal/core"
)

type Provider interface {
	ID() string
	Name() string
	Website() string

	DefaultAccess() core.Access

	Detect(ctx context.Context) (version string, err error)
}

type Runner interface {
	Run(ctx context.Context, prompt, model string, out io.Writer) (core.Usage, error)
}

type ModelLister interface {
	Models(ctx context.Context) ([]string, error)
}
