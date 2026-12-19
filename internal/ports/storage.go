package ports

import (
	"context"
	"time"

	"zeusai/internal/core"
)

type MemoryStore interface {
	ProjectID(ctx context.Context, path string) (int64, error)
	AddEvent(ctx context.Context, e core.Event) (int64, error)
	AddMemory(ctx context.Context, m core.Memory) error
	Search(ctx context.Context, projectID int64, query string, limit int) ([]core.Memory, error)
	Memories(ctx context.Context, projectID int64, kind core.MemoryKind, limit int) ([]core.Memory, error)
	Forget(ctx context.Context, projectID int64) error
	Commits(ctx context.Context, projectID int64) (known, on bool, err error)
	SetCommits(ctx context.Context, projectID int64, on bool) error
}

type UsageStore interface {
	Record(ctx context.Context, u core.UsageRecord) error
	State(ctx context.Context, provider string) (core.ProviderState, error)
	SetState(ctx context.Context, s core.ProviderState) error
	Totals(ctx context.Context, since time.Time) ([]core.UsageTotal, error)
	SetWindows(ctx context.Context, provider string, windows []core.PlanWindow) error
	Windows(ctx context.Context) ([]core.PlanWindow, error)
}

type ConfigStore interface {
	Load() (core.Config, error)
	Save(cfg core.Config) error
}
