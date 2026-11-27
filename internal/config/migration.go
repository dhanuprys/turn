package config

import (
	"os"
	"path/filepath"
	"strings"
)

// MigrateLegacyConfigs moves workspace .yaml/.yml files and subdirectories from
// ~/.config/turn to ~/.config/turn/projects if needed.
// It skips settings.yaml, state files, and hidden files.
func MigrateLegacyConfigs(baseDir ...string) (int, error) {
	turnDir := ExpandPath("~/.config/turn")
	if len(baseDir) > 0 && baseDir[0] != "" {
		turnDir = ExpandPath(baseDir[0])
	}

	if info, err := os.Stat(turnDir); err != nil || !info.IsDir() {
		return 0, nil
	}

	projectsDir := filepath.Join(turnDir, "projects")
	entries, err := os.ReadDir(turnDir)
	if err != nil {
		return 0, err
	}

	migrated := 0
	for _, entry := range entries {
		name := entry.Name()

		// Skip projects folder itself, hidden files, settings, and examples
		if name == "projects" || strings.HasPrefix(name, ".") || name == "examples" {
			continue
		}
		if name == "settings.yaml" || name == "settings.yml" {
			continue
		}

		srcPath := filepath.Join(turnDir, name)

		if entry.IsDir() {
			// Subdirectory containing configs (e.g. stemsifast)
			if err := os.MkdirAll(projectsDir, 0755); err != nil {
				return migrated, err
			}
			destPath := filepath.Join(projectsDir, name)
			if _, err := os.Stat(destPath); os.IsNotExist(err) {
				if err := os.Rename(srcPath, destPath); err == nil {
					migrated++
				}
			}
			continue
		}

		ext := strings.ToLower(filepath.Ext(name))
		if ext == ".yaml" || ext == ".yml" {
			if err := os.MkdirAll(projectsDir, 0755); err != nil {
				return migrated, err
			}
			destPath := filepath.Join(projectsDir, name)
			if _, err := os.Stat(destPath); os.IsNotExist(err) {
				if err := os.Rename(srcPath, destPath); err == nil {
					migrated++
				}
			}
		}
	}

	return migrated, nil
}
