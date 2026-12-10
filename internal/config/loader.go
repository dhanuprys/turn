package config

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

var portRegex = regexp.MustCompile(`(?i)(?:[A-Za-z0-9_]*PORT\s*=\s*|--port(?:=|\s+)|\s+-p\s+)(\d+)`)

// ExpandPath expands `~` and environment variables in the given path.
func ExpandPath(path string) string {
	if path == "" {
		return ""
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = os.Getenv("HOME")
	}
	if path == "~" {
		return home
	}
	if strings.HasPrefix(path, "~/") {
		path = filepath.Join(home, path[2:])
	}
	return os.ExpandEnv(path)
}

// ExtractPort extracts the port number from a command string.
func ExtractPort(cmd string) int {
	matches := portRegex.FindStringSubmatch(cmd)
	if len(matches) > 1 {
		if p, err := strconv.Atoi(matches[1]); err == nil && p > 0 && p <= 65535 {
			return p
		}
	}
	return 0
}

// FindConfigs recursively finds all workspace configs in one or more config directories.
// It searches for .yaml and .yml files. When multiple directories contain a workspace
// with the same key, the earlier directory takes precedence.
func FindConfigs(configDirs ...string) ([]*Workspace, error) {
	var workspaces []*Workspace
	seenKeys := make(map[string]bool)

	for _, rawDir := range configDirs {
		dir := ExpandPath(rawDir)
		if _, err := os.Stat(dir); err != nil {
			continue
		}

		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}

			ext := strings.ToLower(filepath.Ext(path))
			if ext != ".yaml" && ext != ".yml" {
				return nil
			}

			relPath, err := filepath.Rel(dir, path)
			if err != nil {
				return nil
			}

			key := filepath.ToSlash(strings.TrimSuffix(relPath, ext))
			// Skip example template files from standard workspace discovery
			if strings.HasPrefix(key, "examples/") || key == "examples" {
				return nil
			}
			// Skip projects directory from being treated as sub-keys when parent is scanned
			if strings.HasPrefix(key, "projects/") || key == "projects" {
				return nil
			}
			// Skip global settings from being treated as a workspace
			if key == "settings" {
				return nil
			}
			if seenKeys[key] {
				return nil
			}

			ws, err := loadWorkspaceFile(path, key)
			if err != nil {
				fmt.Fprintf(os.Stderr, "warning: failed to load workspace config %s: %v\n", path, err)
				return nil
			}

			seenKeys[key] = true
			workspaces = append(workspaces, ws)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}

	sort.Slice(workspaces, func(i, j int) bool {
		return workspaces[i].Key < workspaces[j].Key
	})

	return workspaces, nil
}

// FindWorkspace finds and loads a single workspace configuration by key across multiple config directories.
// Validates against path traversal characters to ensure lookups cannot escape configured directories.
func FindWorkspace(key string, configDirs ...string) (*Workspace, error) {
	if strings.Contains(key, "..") || filepath.IsAbs(key) {
		return nil, fmt.Errorf("invalid workspace key %q: path traversal characters prohibited", key)
	}

	cleanKey := filepath.ToSlash(key)
	cleanKey = strings.TrimPrefix(cleanKey, "/")
	cleanKey = strings.TrimSuffix(cleanKey, ".yaml")
	cleanKey = strings.TrimSuffix(cleanKey, ".yml")
	cleanKey = strings.TrimSuffix(cleanKey, ".conf")

	for _, rawDir := range configDirs {
		dir := ExpandPath(rawDir)
		dirClean := filepath.Clean(dir)
		if _, err := os.Stat(dirClean); err != nil {
			continue
		}

		candidates := []string{
			filepath.Join(dirClean, cleanKey+".yaml"),
			filepath.Join(dirClean, cleanKey+".yml"),
		}

		for _, cand := range candidates {
			candClean := filepath.Clean(cand)
			rel, err := filepath.Rel(dirClean, candClean)
			if err != nil || strings.HasPrefix(rel, "..") {
				continue
			}

			if info, err := os.Stat(candClean); err == nil && !info.IsDir() {
				return loadWorkspaceFile(candClean, cleanKey)
			}
		}
	}

	return nil, fmt.Errorf("workspace config not found for key: %s (searched in %v)", key, configDirs)
}

// LoadWorkspace loads a single workspace configuration by key or file name from a directory.
func LoadWorkspace(configDir string, key string) (*Workspace, error) {
	return FindWorkspace(key, configDir)
}

// loadWorkspaceFile reads and parses a YAML workspace configuration file.
func loadWorkspaceFile(filePath string, key string) (*Workspace, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file %s: %w", filePath, err)
	}

	var ws Workspace
	if err := yaml.Unmarshal(data, &ws); err != nil {
		return nil, fmt.Errorf("failed to parse yaml in %s: %w", filePath, err)
	}

	ws.Key = key
	ws.ConfigPath = filePath

	if ws.Name == "" {
		ws.Name = key
	}

	ws.Directory = ExpandPath(ws.Directory)

	for i := range ws.Services {
		svc := &ws.Services[i]

		if svc.Directory == "" || svc.Directory == "." {
			svc.Directory = ws.Directory
		} else {
			expandedDir := ExpandPath(svc.Directory)
			if filepath.IsAbs(expandedDir) {
				svc.Directory = expandedDir
			} else {
				svc.Directory = filepath.Join(ws.Directory, expandedDir)
			}
		}

		if svc.Port == 0 {
			svc.Port = ExtractPort(svc.Command)
		}
	}

	ws.TotalServices = len(ws.Services)

	return &ws, nil
}

// WorkspaceDirIssue describes a workspace whose configured Directory is missing or invalid.
type WorkspaceDirIssue struct {
	Key       string // workspace key
	Directory string // expanded directory path from config
	Reason    string // human-readable reason (e.g. "directory does not exist")
}

// ValidateWorkspaces checks that each workspace's configured Directory exists on disk.
// Returns a slice of issues for workspaces with missing, unset, or non-directory paths.
func ValidateWorkspaces(workspaces []*Workspace) []WorkspaceDirIssue {
	var issues []WorkspaceDirIssue
	for _, ws := range workspaces {
		dir := ws.Directory
		if dir == "" {
			issues = append(issues, WorkspaceDirIssue{
				Key:       ws.Key,
				Directory: "<unset>",
				Reason:    "directory not configured",
			})
			continue
		}
		info, err := os.Stat(dir)
		if err != nil {
			if os.IsNotExist(err) {
				issues = append(issues, WorkspaceDirIssue{
					Key:       ws.Key,
					Directory: dir,
					Reason:    "directory does not exist",
				})
			} else {
				issues = append(issues, WorkspaceDirIssue{
					Key:       ws.Key,
					Directory: dir,
					Reason:    err.Error(),
				})
			}
			continue
		}
		if !info.IsDir() {
			issues = append(issues, WorkspaceDirIssue{
				Key:       ws.Key,
				Directory: dir,
				Reason:    "path is not a directory",
			})
		}
	}
	return issues
}
