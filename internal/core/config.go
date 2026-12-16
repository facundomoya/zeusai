package core

// Config is generated and kept up to date by Zeus; users never edit it.
type Config struct {
	Providers map[string]ProviderConfig `yaml:"providers,omitempty"`
	Tasks     map[TaskType]Assignment   `yaml:"tasks,omitempty"`
}

// ProviderConfig holds what the user chose for one provider.
// KeySource says where an API key lives, never the key itself.
type ProviderConfig struct {
	Enabled   bool   `yaml:"enabled"`
	Access    Access `yaml:"access,omitempty"`
	Plan      string `yaml:"plan,omitempty"`
	KeySource string `yaml:"key_source,omitempty"`
}

// Assignment is the AI and model that run one kind of task.
// An empty model means the AI's own default.
type Assignment struct {
	Provider string `yaml:"provider"`
	Model    string `yaml:"model,omitempty"`
}

// DefaultConfig is used the first time Zeus runs.
func DefaultConfig() Config {
	return Config{}
}
