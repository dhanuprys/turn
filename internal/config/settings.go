package config

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Default port range constants for safe developer allocation.
// The 20000-29999 band avoids macOS ephemeral ports (49152+), Linux ephemeral ports (32768+),
// privileged ports (<1024), and crowded low-dev ports (3000, 5000, 8000).
const (
	DefaultPortMin = 20000
	DefaultPortMax = 29999
)

// DefaultReservedPorts contains common database, local infrastructure, and macOS system ports.
var DefaultReservedPorts = []int{
	80,    // Standard HTTP
	443,   // Standard HTTPS
	3000,  // Standard Web UI
	3306,  // MySQL
	5000,  // macOS AirPlay Receiver
	5432,  // PostgreSQL
	6379,  // Redis
	7000,  // macOS Control Center / AirPlay
	7700,  // Meilisearch
	8000,  // Common Dev API
	8080,  // Common Dev API
	8123,  // ClickHouse HTTP
	9000,  // S3 / RustFS / PHP-FPM
	27017, // MongoDB (in the 20000-29999 band)
}

// RestrictedPortEntry represents an entry under `restricted_ports` in settings.yaml.
// It accepts either a scalar port/range (e.g. 20150 or "20110-20115") or an object
// with `port` and `name`.
type RestrictedPortEntry struct {
	Port string `yaml:"port"`
	Name string `yaml:"name,omitempty"`
}

// UnmarshalYAML allows restricted_ports items to be written as bare numbers,
// range strings, or { port, name } objects.
func (r *RestrictedPortEntry) UnmarshalYAML(value *yaml.Node) error {
	switch value.Kind {
	case yaml.ScalarNode:
		r.Port = strings.TrimSpace(value.Value)
		r.Name = ""
		return nil
	case yaml.MappingNode:
		type rawEntry struct {
			Port string `yaml:"port"`
			Name string `yaml:"name"`
		}
		var raw rawEntry
		if err := value.Decode(&raw); err != nil {
			return err
		}
		r.Port = strings.TrimSpace(raw.Port)
		r.Name = strings.TrimSpace(raw.Name)
		return nil
	default:
		return fmt.Errorf("restricted_ports entry must be a port number, range string, or {port, name} mapping")
	}
}

// Settings represents global Turn configuration loaded from ~/.config/turn/settings.yaml
type Settings struct {
	PortAllocation  PortAllocationSettings `yaml:"port_allocation"`
	AutoUpdate      AutoUpdateSettings     `yaml:"auto_update"`
	RestrictedPorts []RestrictedPortEntry  `yaml:"restricted_ports,omitempty"`
}

// AutoUpdateSettings defines rules for background update checks and alerts.
type AutoUpdateSettings struct {
	Enabled       *bool `yaml:"enabled,omitempty"`
	IntervalHours int   `yaml:"interval_hours,omitempty"`
}

// IsAutoUpdateEnabled returns true unless explicitly set to false in settings.
func (s *Settings) IsAutoUpdateEnabled() bool {
	if s.AutoUpdate.Enabled != nil {
		return *s.AutoUpdate.Enabled
	}
	return true
}

// GetAutoUpdateIntervalHours returns the check frequency in hours (default: 24).
func (s *Settings) GetAutoUpdateIntervalHours() int {
	if s.AutoUpdate.IntervalHours > 0 {
		return s.AutoUpdate.IntervalHours
	}
	return 24
}

// PortAllocationSettings defines rules for finding and assigning clean ports.
type PortAllocationSettings struct {
	Range    string `yaml:"range,omitempty"`
	Min      int    `yaml:"min,omitempty"`
	Max      int    `yaml:"max,omitempty"`
	Reserved []int  `yaml:"reserved,omitempty"`
}

// ParsePortRange parses a range string like "20000-29999" or "20000:29999".
func ParsePortRange(rangeStr string) (int, int, error) {
	rangeStr = strings.TrimSpace(rangeStr)
	if rangeStr == "" {
		return DefaultPortMin, DefaultPortMax, nil
	}

	sep := "-"
	if strings.Contains(rangeStr, ":") {
		sep = ":"
	}

	parts := strings.Split(rangeStr, sep)
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("invalid port range %q: expected format 'min-max' (e.g. 20000-29999)", rangeStr)
	}

	minVal, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return 0, 0, fmt.Errorf("invalid min port in range %q: %w", rangeStr, err)
	}

	maxVal, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil {
		return 0, 0, fmt.Errorf("invalid max port in range %q: %w", rangeStr, err)
	}

	if minVal <= 0 || minVal > 65535 {
		return 0, 0, fmt.Errorf("min port %d out of valid range (1-65535)", minVal)
	}
	if maxVal <= 0 || maxVal > 65535 {
		return 0, 0, fmt.Errorf("max port %d out of valid range (1-65535)", maxVal)
	}
	if minVal > maxVal {
		return 0, 0, fmt.Errorf("min port %d cannot be greater than max port %d", minVal, maxVal)
	}

	return minVal, maxVal, nil
}

// GetPortRange returns the effective min and max ports configured in settings.
func (s *Settings) GetPortRange() (int, int, error) {
	if s.PortAllocation.Range != "" {
		return ParsePortRange(s.PortAllocation.Range)
	}

	minVal := s.PortAllocation.Min
	maxVal := s.PortAllocation.Max

	if minVal > 0 && maxVal > 0 {
		if minVal > maxVal {
			return 0, 0, fmt.Errorf("min port %d cannot be greater than max port %d", minVal, maxVal)
		}
		if minVal > 65535 || maxVal > 65535 {
			return 0, 0, fmt.Errorf("ports out of valid range (1-65535)")
		}
		return minVal, maxVal, nil
	}

	if minVal > 0 && maxVal == 0 {
		return minVal, DefaultPortMax, nil
	}

	return DefaultPortMin, DefaultPortMax, nil
}

// parsePortSpec parses either a single port ("20100") or a range ("20110-20115" / "20110:20115").
func parsePortSpec(spec string) ([]int, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, fmt.Errorf("empty port value")
	}
	if strings.Contains(spec, "-") || strings.Contains(spec, ":") {
		minVal, maxVal, err := ParsePortRange(spec)
		if err != nil {
			return nil, err
		}
		ports := make([]int, 0, maxVal-minVal+1)
		for p := minVal; p <= maxVal; p++ {
			ports = append(ports, p)
		}
		return ports, nil
	}
	p, err := strconv.Atoi(spec)
	if err != nil || p <= 0 || p > 65535 {
		return nil, fmt.Errorf("invalid port %q (expected 1-65535 or 'min-max')", spec)
	}
	return []int{p}, nil
}

func (s *Settings) validate() error {
	for _, entry := range s.RestrictedPorts {
		if _, err := parsePortSpec(entry.Port); err != nil {
			return fmt.Errorf("invalid restricted_ports entry %q: %w", entry.Port, err)
		}
	}
	return nil
}

// GetRestrictedPorts returns a map of explicitly restricted ports (from `restricted_ports`
// and `port_allocation.reserved`) to their descriptive label. It excludes DefaultReservedPorts
// so built-in allocator defaults do not clutter `turn check` or `turn ports`.
func (s *Settings) GetRestrictedPorts() map[int]string {
	result := make(map[int]string)

	for _, p := range s.PortAllocation.Reserved {
		if p > 0 && p <= 65535 {
			result[p] = "reserved"
		}
	}

	for _, entry := range s.RestrictedPorts {
		ports, err := parsePortSpec(entry.Port)
		if err != nil {
			continue
		}
		label := strings.TrimSpace(entry.Name)
		if label == "" {
			label = "restricted"
		}
		for _, p := range ports {
			result[p] = label
		}
	}

	return result
}

// GetReservedPorts returns a deduplicated and sorted list of all reserved ports
// for `turn next-port` allocation (DefaultReservedPorts + port_allocation.reserved + restricted_ports).
func (s *Settings) GetReservedPorts() []int {
	seen := make(map[int]bool)
	var result []int

	for _, p := range DefaultReservedPorts {
		if !seen[p] {
			seen[p] = true
			result = append(result, p)
		}
	}

	for _, p := range s.PortAllocation.Reserved {
		if p > 0 && p <= 65535 && !seen[p] {
			seen[p] = true
			result = append(result, p)
		}
	}

	for p := range s.GetRestrictedPorts() {
		if !seen[p] {
			seen[p] = true
			result = append(result, p)
		}
	}

	sort.Ints(result)
	return result
}

// DefaultSettingsTemplate returns a starter settings.yaml content for new setups.
func DefaultSettingsTemplate() string {
	return `# Global Turn settings
# Documentation: https://github.com/dhanuprys/turn

port_allocation:
  range: "20000-29999"

# Ports reserved for external / non-Turn projects on this machine.
# Turn will warn if any workspace declares these ports, flag them in 'turn ports',
# and never allocate them via 'turn next-port'.
#
# Examples:
# restricted_ports:
#   - port: 20100
#     name: Legacy Billing App
#   - port: 20110-20115
#     name: External Worker Pool
#   - 20150
restricted_ports: []
`
}

// LoadSettings attempts to load settings.yaml from candidate directories.
// If dirs are provided, those directories (and their parent directories, to support
// passing ~/.config/turn/projects) take precedence over ~/.config/turn.
// If none exist, it returns default settings without an error.
func LoadSettings(dirs ...string) (*Settings, error) {
	settings := &Settings{}

	var allDirs []string
	seen := make(map[string]bool)
	addDir := func(d string) {
		expanded := ExpandPath(d)
		if expanded == "" || seen[expanded] {
			return
		}
		seen[expanded] = true
		allDirs = append(allDirs, expanded)
	}

	if len(dirs) > 0 {
		for _, d := range dirs {
			addDir(d)
			if d != "" {
				addDir(filepath.Dir(ExpandPath(d)))
			}
		}
	} else {
		addDir("~/.config/turn")
	}

	for _, dir := range allDirs {
		for _, name := range []string{"settings.yaml", "settings.yml"} {
			path := filepath.Join(dir, name)
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}

			if err := yaml.Unmarshal(data, settings); err != nil {
				return nil, fmt.Errorf("failed to parse settings file at %s: %w", path, err)
			}
			if err := settings.validate(); err != nil {
				return nil, fmt.Errorf("invalid settings file at %s: %w", path, err)
			}
			return settings, nil
		}
	}

	return settings, nil
}
