package config

// Workspace represents a project development environment configuration.
type Workspace struct {
	Name          string            `yaml:"name" json:"name"`
	Directory     string            `yaml:"directory" json:"directory"`
	Docker        []string          `yaml:"docker,omitempty" json:"docker,omitempty"`
	Env           map[string]string `yaml:"env,omitempty" json:"env,omitempty"`
	Services      []Service         `yaml:"services" json:"services"`
	Key           string            `yaml:"-" json:"key"`
	ConfigPath    string            `yaml:"-" json:"config_path"`
	TotalServices int               `yaml:"-" json:"-"`
}

// Service represents a single process/server to launch within a workspace tab.
type Service struct {
	ID        string            `yaml:"id,omitempty" json:"id,omitempty"`
	Name      string            `yaml:"name" json:"name"`
	Directory string            `yaml:"directory,omitempty" json:"directory,omitempty"`
	Command   string            `yaml:"command" json:"command"`
	Port      int               `yaml:"port,omitempty" json:"port,omitempty"`
	Env       map[string]string `yaml:"env,omitempty" json:"env,omitempty"`
}
