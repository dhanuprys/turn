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

// Settings represents global Turn configuration loaded from ~/.config/turn/settings.yaml
type Settings struct {
	PortAllocation PortAllocationSettings `yaml:"port_allocation"`
	AutoUpdate     AutoUpdateSettings     `yaml:"auto_update"`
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

// GetReservedPorts returns a deduplicated and sorted list of all reserved ports.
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

	sort.Ints(result)
	return result
}

// LoadSettings attempts to load settings.yaml from candidate directories.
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

	addDir("~/.config/turn")
	for _, d := range dirs {
		addDir(d)
		if d != "" {
			addDir(filepath.Dir(ExpandPath(d)))
		}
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
			return settings, nil
		}
	}

	return settings, nil
}
