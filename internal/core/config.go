package core

type Config struct {
	Providers map[string]ProviderConfig `yaml:"providers,omitempty"`
	Tasks     map[TaskType]Assignment   `yaml:"tasks,omitempty"`
	SoundOff  bool                      `yaml:"sound_off,omitempty"`
}

type ProviderConfig struct {
	Enabled   bool   `yaml:"enabled"`
	Access    Access `yaml:"access,omitempty"`
	Plan      string `yaml:"plan,omitempty"`
	KeySource string `yaml:"key_source,omitempty"`
}

type Assignment struct {
	Provider string `yaml:"provider"`
	Model    string `yaml:"model,omitempty"`
}

func DefaultConfig() Config {
	return Config{}
}
