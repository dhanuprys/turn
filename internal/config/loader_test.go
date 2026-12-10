package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExtractPort(t *testing.T) {
	tests := []struct {
		name     string
		cmd      string
		expected int
	}{
		{"PORT standard", "PORT=8080 go tool air", 8080},
		{"SERVER_PORT", "SERVER_PORT=20221 go tool air", 20221},
		{"API_PORT", "API_PORT=30301 bun run serve", 30301},
		{"--port with equals", "php artisan serve --port=20271", 20271},
		{"--port with space", "npm run dev -- --port 20270", 20270},
		{"-p flag", "node server.js -p 4000", 4000},
		{"no port", "php artisan queue:work", 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ExtractPort(tt.cmd)
			if got != tt.expected {
				t.Errorf("ExtractPort(%q) = %d; want %d", tt.cmd, got, tt.expected)
			}
		})
	}
}

func TestExpandPath(t *testing.T) {
	home, _ := os.UserHomeDir()
	tests := []struct {
		input    string
		expected string
	}{
		{"", ""},
		{"~", home},
		{"~/DevSpace", filepath.Join(home, "DevSpace")},
		{"/var/log", "/var/log"},
	}

	for _, tt := range tests {
		got := ExpandPath(tt.input)
		if got != tt.expected {
			t.Errorf("ExpandPath(%q) = %q; want %q", tt.input, got, tt.expected)
		}
	}
}

func TestFindConfigs(t *testing.T) {
	tempDir := t.TempDir()

	// Create sample configs in tempDir
	sample1 := `
name: Sample One
directory: ~/Projects/sample1
services:
  - name: API
    command: PORT=3000 air
`
	subDir := filepath.Join(tempDir, "group")
	if err := os.MkdirAll(subDir, 0755); err != nil {
		t.Fatalf("failed to create subDir: %v", err)
	}

	sample2 := `
name: Group App
directory: ~/Projects/group
services:
  - name: Web
    command: npm run dev -- --port 4000
`
	if err := os.WriteFile(filepath.Join(tempDir, "sample1.yaml"), []byte(sample1), 0644); err != nil {
		t.Fatalf("failed to write sample1: %v", err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "app.yaml"), []byte(sample2), 0644); err != nil {
		t.Fatalf("failed to write app: %v", err)
	}

	configs, err := FindConfigs(tempDir)
	if err != nil {
		t.Fatalf("FindConfigs failed: %v", err)
	}

	if len(configs) != 2 {
		t.Errorf("expected 2 configs, got %d", len(configs))
	}

	foundGroupApp := false
	for _, ws := range configs {
		if ws.Key == "group/app" {
			foundGroupApp = true
			if len(ws.Services) != 1 {
				t.Errorf("expected 1 service in group/app, got %d", len(ws.Services))
			}
			if ws.Services[0].Port != 4000 {
				t.Errorf("expected port 4000, got %d", ws.Services[0].Port)
			}
		}
	}

	if !foundGroupApp {
		t.Errorf("group/app config not found in FindConfigs result")
	}
}

func TestFindWorkspaceTraversal(t *testing.T) {
	tempDir := t.TempDir()

	// Path traversal with .. should be rejected
	if _, err := FindWorkspace("../evil", tempDir); err == nil {
		t.Errorf("expected error for path traversal with '..', got nil")
	}

	// Absolute path should be rejected
	if _, err := FindWorkspace("/etc/passwd", tempDir); err == nil {
		t.Errorf("expected error for absolute path traversal, got nil")
	}
}

func TestLoadWorkspace(t *testing.T) {
	tempDir := t.TempDir()
	content := `
name: Test App
directory: ~/Projects/test-app
services:
  - name: Backend
    directory: api
    command: PORT=8080 go run .
  - name: Frontend
    directory: web
    command: npm run dev -- --port 3000
`
	if err := os.WriteFile(filepath.Join(tempDir, "testapp.yaml"), []byte(content), 0644); err != nil {
		t.Fatalf("failed to write testapp: %v", err)
	}

	ws, err := LoadWorkspace(tempDir, "testapp")
	if err != nil {
		t.Fatalf("LoadWorkspace failed: %v", err)
	}

	if ws.Name != "Test App" {
		t.Errorf("expected Name 'Test App', got %q", ws.Name)
	}
	if ws.Key != "testapp" {
		t.Errorf("expected Key 'testapp', got %q", ws.Key)
	}
	if len(ws.Services) != 2 {
		t.Errorf("expected 2 services, got %d", len(ws.Services))
	}

	// Test auto port detection / explicit ports
	if ws.Services[0].Port != 8080 {
		t.Errorf("expected port 8080 for service 0, got %d", ws.Services[0].Port)
	}
	if ws.Services[1].Port != 3000 {
		t.Errorf("expected port 3000 for service 1, got %d", ws.Services[1].Port)
	}

	// Test relative directory expansion
	home, _ := os.UserHomeDir()
	expectedDir := filepath.Join(home, "Projects/test-app/api")
	if ws.Services[0].Directory != expectedDir {
		t.Errorf("expected service directory %q, got %q", expectedDir, ws.Services[0].Directory)
	}
}

func TestValidateWorkspaces(t *testing.T) {
	home, _ := os.UserHomeDir()

	// Create one existing directory and leave others missing
	existingDir := t.TempDir()
	missingDir := filepath.Join(home, "Projects", "__turn_validate_test_missing__")

	workspaces := []*Workspace{
		{Key: "ok-ws", Name: "OK Workspace", Directory: existingDir},
		{Key: "missing-ws", Name: "Missing Workspace", Directory: missingDir},
		{Key: "unset-ws", Name: "Unset Workspace", Directory: ""},
		{Key: "file-ws", Name: "File Not Dir Workspace", Directory: filepath.Join(existingDir, "notadir")},
	}

	// Make the "file" workspace point at an actual file (not a dir)
	if err := os.WriteFile(filepath.Join(existingDir, "notadir"), []byte("not a dir"), 0644); err != nil {
		t.Fatalf("failed to create notadir file: %v", err)
	}

	issues := ValidateWorkspaces(workspaces)

	// Expect 3 issues: missing, unset, file-not-dir
	if len(issues) != 3 {
		t.Fatalf("expected 3 directory issues, got %d: %+v", len(issues), issues)
	}

	byKey := map[string]WorkspaceDirIssue{}
	for _, issue := range issues {
		byKey[issue.Key] = issue
	}

	if _, ok := byKey["missing-ws"]; !ok {
		t.Errorf("expected missing-ws to be flagged, got %+v", byKey)
	}
	if _, ok := byKey["unset-ws"]; !ok {
		t.Errorf("expected unset-ws to be flagged, got %+v", byKey)
	}
	if _, ok := byKey["file-ws"]; !ok {
		t.Errorf("expected file-ws to be flagged, got %+v", byKey)
	}
	if _, ok := byKey["ok-ws"]; ok {
		t.Errorf("ok-ws should not be flagged, got %+v", byKey)
	}
}
