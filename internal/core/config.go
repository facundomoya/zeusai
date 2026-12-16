package core

// Mode is how the router decides which provider runs a task.
type Mode string

const (
	ModeAuto    Mode = "auto"
	ModeSuggest Mode = "suggest"
	ModeManual  Mode = "manual"
)

// Priority sets what the router values most when scoring candidates.
type Priority string

const (
	PriorityBalanced Priority = "balanced"
	PriorityQuality  Priority = "quality"
	PrioritySaving   Priority = "saving"
	PrioritySpeed    Priority = "speed"
)

// Config is generated and kept up to date by Zeus; users never edit it.
type Config struct {
	Mode      Mode                      `yaml:"mode"`
	Priority  Priority                  `yaml:"priority"`
	Providers map[string]ProviderConfig `yaml:"providers,omitempty"`
}

// ProviderConfig holds what the user chose for one provider.
// KeySource says where an API key lives, never the key itself.
type ProviderConfig struct {
	Enabled   bool   `yaml:"enabled"`
	Access    Access `yaml:"access,omitempty"`
	Plan      string `yaml:"plan,omitempty"`
	KeySource string `yaml:"key_source,omitempty"`
}

// DefaultConfig is used the first time Zeus runs.
func DefaultConfig() Config {
	return Config{Mode: ModeSuggest, Priority: PriorityBalanced}
}
