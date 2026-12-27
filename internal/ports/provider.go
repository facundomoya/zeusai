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
	Run(ctx context.Context, prompt, model string, opts core.RunOptions, out io.Writer) (core.Usage, error)
}

type FileReader interface {
	Reads(kind core.FileKind) bool
}

type Noted interface {
	Note() string
}

type ActivityWriter interface {
	Activity(text string)
}

type Clipboard interface {
	Copy(text string) error
}

type VersionControl interface {
	Repo(ctx context.Context, dir string) bool
	Snapshot(ctx context.Context, dir string) (string, error)
	Changed(ctx context.Context, dir, from, to string) ([]string, error)
	Commit(ctx context.Context, dir, message string, files []string) error
	Restore(ctx context.Context, dir, snapshot string, files []string) error
}

type FilePicker interface {
	Pick() ([]string, error)
}

type Updater interface {
	Latest(ctx context.Context) (version string, err error)
	Install(ctx context.Context, version string) error
}

type SoundPlayer interface {
	Click()
	Confirm()
}

type ModelLister interface {
	Models(ctx context.Context) ([]string, error)
}
