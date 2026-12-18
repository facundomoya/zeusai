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
	Run(ctx context.Context, prompt, model string, commands bool, out io.Writer) (core.Usage, error)
}

type ActivityWriter interface {
	Activity(text string)
}

type Clipboard interface {
	Copy(text string) error
}

type SoundPlayer interface {
	Click()
	Confirm()
}

type ModelLister interface {
	Models(ctx context.Context) ([]string, error)
}
