// Package ports holds the interfaces the core needs. Adapters implement them;
// the core never imports an adapter.
package ports

import (
	"context"

	"zeusai/internal/core"
)

// MemoryStore keeps what happened in each project.
type MemoryStore interface {
	ProjectID(ctx context.Context, path string) (int64, error)
	AddEvent(ctx context.Context, e core.Event) (int64, error)
	AddMemory(ctx context.Context, m core.Memory) error
	Search(ctx context.Context, projectID int64, query string, limit int) ([]core.Memory, error)
}

// UsageStore keeps provider calls and the state of each provider.
type UsageStore interface {
	Record(ctx context.Context, u core.UsageRecord) error
	State(ctx context.Context, provider string) (core.ProviderState, error)
	SetState(ctx context.Context, s core.ProviderState) error
}

// ConfigStore loads and saves the generated configuration.
type ConfigStore interface {
	Load() (core.Config, error)
	Save(cfg core.Config) error
}

// SecretStore keeps API keys out of the configuration file.
type SecretStore interface {
	Get(name string) (string, error)
	Set(name, value string) error
}
