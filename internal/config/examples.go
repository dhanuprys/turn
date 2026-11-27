package config

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Example represents a workspace configuration template.
type Example struct {
	Name        string   `json:"name"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Path        string   `json:"path,omitempty"`
	Docker      []string `json:"docker,omitempty"`
	Services    []string `json:"services"`
	Content     string   `json:"content"`
}

// Built-in example YAML templates so Turn is 100% self-contained even without git or config files.
var builtinExamples = map[string]string{
	"fullstack": `# Example Fullstack Web Application
# Copy this to ~/.config/turn/my-app.yaml and customize for your project

name: Fullstack Workspace
directory: ~/Projects/my-app

# Optional Docker services from local development environment
docker:
  - postgres17
  - redis

# Environment variables shared by all services in this workspace
env:
  NODE_ENV: development

services:
  - name: Backend API
    directory: backend
    command: air
    port: 8080

  - name: Frontend UI
    directory: frontend
    command: npm run dev -- --port 3000
    port: 3000
`,
	"microservices": `# Example Microservices Stack
# Copy this to ~/.config/turn/microservices.yaml and customize for your project

name: Microservices Platform
directory: ~/Projects/platform

docker:
  - postgres17
  - redis
  - mongodb

services:
  - name: API Gateway
    directory: services/gateway
    command: go run .
    port: 8000

  - name: Auth Service
    directory: services/auth
    command: bun run start
    port: 8001

  - name: Worker Service
    directory: services/worker
    command: python3 -m uvicorn main:app --port 8002 --reload
    port: 8002

  - name: Web Dashboard
    directory: apps/web
    command: npm run dev -- --port 3000
    port: 3000
`,
}

// resolveExampleDirs returns candidate directories where example templates might reside on disk.
func resolveExampleDirs(customDirs ...string) []string {
	var dirs []string
	seen := make(map[string]bool)

	addDir := func(d string) {
		expanded := ExpandPath(d)
		if expanded == "" || seen[expanded] {
			return
		}
		if info, err := os.Stat(expanded); err == nil && info.IsDir() {
			seen[expanded] = true
			dirs = append(dirs, expanded)
		}
	}

	for _, d := range customDirs {
		addDir(d)
	}

	// 1. Current working directory ./configs/examples
	addDir("configs/examples")

	// 2. Relative to executable
	if exePath, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exePath)
		addDir(filepath.Join(exeDir, "configs", "examples"))
		addDir(filepath.Join(exeDir, "..", "configs", "examples"))
	}

	// 3. ~/.turn/configs/examples
	addDir("~/.turn/configs/examples")

	// 4. $TURN_HOME/configs/examples
	if turnHome := os.Getenv("TURN_HOME"); turnHome != "" {
		addDir(filepath.Join(turnHome, "configs", "examples"))
	}

	// 5. User custom templates in ~/.config/turn/examples
	addDir("~/.config/turn/examples")

	return dirs
}

// parseExample processes raw YAML string into an Example struct.
func parseExample(name, content, path string) *Example {
	var raw struct {
		Name     string   `yaml:"name"`
		Docker   []string `yaml:"docker"`
		Services []struct {
			Name    string `yaml:"name"`
			Port    int    `yaml:"port"`
			Command string `yaml:"command"`
		} `yaml:"services"`
	}

	_ = yaml.Unmarshal([]byte(content), &raw)

	title := raw.Name
	if title == "" {
		title = strings.Title(name)
	}

	// Extract top description comment if present
	description := ""
	lines := strings.Split(content, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			comment := strings.TrimSpace(strings.TrimPrefix(line, "#"))
			if !strings.HasPrefix(strings.ToLower(comment), "copy this") && comment != "" {
				if description == "" {
					description = comment
				}
			}
		} else if line != "" {
			break
		}
	}
	if description == "" {
		description = title
	}

	var services []string
	for _, s := range raw.Services {
		p := s.Port
		if p == 0 {
			p = ExtractPort(s.Command)
		}
		if p > 0 {
			services = append(services, fmt.Sprintf("%s (:%d)", s.Name, p))
		} else {
			services = append(services, s.Name)
		}
	}

	return &Example{
		Name:        name,
		Title:       title,
		Description: description,
		Path:        path,
		Docker:      raw.Docker,
		Services:    services,
		Content:     content,
	}
}

// GetExamples returns all available workspace examples.
// It loads files from disk if available and falls back to built-in templates.
func GetExamples(customDirs ...string) ([]*Example, error) {
	exampleMap := make(map[string]*Example)

	// 1. Load built-in defaults first
	for name, content := range builtinExamples {
		exampleMap[name] = parseExample(name, content, "embedded")
	}

	// 2. Discover and override with disk examples
	dirs := resolveExampleDirs(customDirs...)
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			ext := strings.ToLower(filepath.Ext(entry.Name()))
			if ext != ".yaml" && ext != ".yml" {
				continue
			}
			name := strings.TrimSuffix(entry.Name(), ext)
			filePath := filepath.Join(dir, entry.Name())
			data, err := os.ReadFile(filePath)
			if err != nil {
				continue
			}
			exampleMap[name] = parseExample(name, string(data), filePath)
		}
	}

	var result []*Example
	for _, ex := range exampleMap {
		result = append(result, ex)
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].Name < result[j].Name
	})

	return result, nil
}

// GetExample returns a single example by name.
func GetExample(name string, customDirs ...string) (*Example, error) {
	name = strings.TrimSuffix(strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), ".yaml"), ".yml")
	examples, err := GetExamples(customDirs...)
	if err != nil {
		return nil, err
	}

	for _, ex := range examples {
		if strings.EqualFold(ex.Name, name) {
			return ex, nil
		}
	}

	var available []string
	for _, ex := range examples {
		available = append(available, ex.Name)
	}

	return nil, fmt.Errorf("example %q not found. Available examples: %s", name, strings.Join(available, ", "))
}

// CopyExample copies an example template to the target directory (e.g. ~/.config/turn)
// as <asName>.yaml or <name>.yaml.
func CopyExample(name, destDir, asName string, force bool, customDirs ...string) (string, error) {
	ex, err := GetExample(name, customDirs...)
	if err != nil {
		return "", err
	}

	if destDir == "" {
		destDir = ExpandPath("~/.config/turn/projects")
	} else {
		destDir = ExpandPath(destDir)
	}

	if err := os.MkdirAll(destDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create target directory %s: %w", destDir, err)
	}

	targetName := asName
	if targetName == "" {
		targetName = ex.Name
	}
	if strings.Contains(targetName, "..") || strings.Contains(targetName, "/") || strings.Contains(targetName, "\\") {
		return "", fmt.Errorf("invalid example target name %q: path traversal characters prohibited", targetName)
	}
	targetName = strings.TrimSuffix(strings.TrimSuffix(targetName, ".yaml"), ".yml")
	destFile := filepath.Join(destDir, targetName+".yaml")

	if !force {
		if _, err := os.Stat(destFile); err == nil {
			return "", fmt.Errorf("file %s already exists. Use --force to overwrite", destFile)
		}
	}

	if err := os.WriteFile(destFile, []byte(ex.Content), 0644); err != nil {
		return "", fmt.Errorf("failed to write %s: %w", destFile, err)
	}

	return destFile, nil
}
