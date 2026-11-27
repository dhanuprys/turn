package config

// Workspace represents a project development environment configuration.
type Workspace struct {
	Name       string            `yaml:"name"`
	Directory  string            `yaml:"directory"`
	Docker     []string          `yaml:"docker,omitempty"`
	Env        map[string]string `yaml:"env,omitempty"`
	Services   []Service         `yaml:"services"`
	Key        string            `yaml:"-"`
	ConfigPath string            `yaml:"-"`
}

// Service represents a single process/server to launch within a workspace tab.
type Service struct {
	Name      string            `yaml:"name"`
	Directory string            `yaml:"directory,omitempty"`
	Command   string            `yaml:"command"`
	Port      int               `yaml:"port,omitempty"`
	Env       map[string]string `yaml:"env,omitempty"`
}
