package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGetExamplesBuiltin(t *testing.T) {
	// Call GetExamples without custom dirs
	examples, err := GetExamples()
	if err != nil {
		t.Fatalf("GetExamples() failed: %v", err)
	}

	if len(examples) < 2 {
		t.Fatalf("expected at least 2 built-in examples, got %d", len(examples))
	}

	foundFullstack := false
	foundMicroservices := false

	for _, ex := range examples {
		if ex.Name == "fullstack" {
			foundFullstack = true
			if len(ex.Services) != 2 {
				t.Errorf("expected 2 services in fullstack, got %d", len(ex.Services))
			}
			if !strings.Contains(ex.Content, "name: Fullstack Workspace") {
				t.Errorf("fullstack content missing name field")
			}
		}
		if ex.Name == "microservices" {
			foundMicroservices = true
			if len(ex.Services) != 4 {
				t.Errorf("expected 4 services in microservices, got %d", len(ex.Services))
			}
		}
	}

	if !foundFullstack {
		t.Errorf("builtin example 'fullstack' not found")
	}
	if !foundMicroservices {
		t.Errorf("builtin example 'microservices' not found")
	}
}

func TestGetExample(t *testing.T) {
	ex, err := GetExample("fullstack")
	if err != nil {
		t.Fatalf("GetExample('fullstack') failed: %v", err)
	}
	if ex.Name != "fullstack" {
		t.Errorf("expected name 'fullstack', got %q", ex.Name)
	}

	// Case insensitivity and extension stripping
	exYaml, err := GetExample("Fullstack.yaml")
	if err != nil {
		t.Fatalf("GetExample('Fullstack.yaml') failed: %v", err)
	}
	if exYaml.Name != "fullstack" {
		t.Errorf("expected name 'fullstack', got %q", exYaml.Name)
	}

	// Non-existent example
	_, err = GetExample("unknown-sample")
	if err == nil {
		t.Errorf("expected error for unknown-sample, got nil")
	}
}

func TestCopyExample(t *testing.T) {
	tempDest := t.TempDir()

	// 1. Copy fullstack as default name
	destPath, err := CopyExample("fullstack", tempDest, "", false)
	if err != nil {
		t.Fatalf("CopyExample failed: %v", err)
	}

	expectedFile := filepath.Join(tempDest, "fullstack.yaml")
	if destPath != expectedFile {
		t.Errorf("expected destPath %q, got %q", expectedFile, destPath)
	}

	data, err := os.ReadFile(destPath)
	if err != nil {
		t.Fatalf("failed to read copied file: %v", err)
	}
	if !strings.Contains(string(data), "name: Fullstack Workspace") {
		t.Errorf("copied file missing expected content")
	}

	// 2. Prevent overwrite without force
	_, err = CopyExample("fullstack", tempDest, "", false)
	if err == nil {
		t.Errorf("expected error when copying without force over existing file")
	}

	// 3. Overwrite with force
	_, err = CopyExample("fullstack", tempDest, "", true)
	if err != nil {
		t.Errorf("expected success when copying with force: %v", err)
	}

	// 4. Custom name with --as
	destCustom, err := CopyExample("microservices", tempDest, "my-stack", false)
	if err != nil {
		t.Fatalf("CopyExample with custom name failed: %v", err)
	}
	expectedCustom := filepath.Join(tempDest, "my-stack.yaml")
	if destCustom != expectedCustom {
		t.Errorf("expected destCustom %q, got %q", expectedCustom, destCustom)
	}

	// 5. Path traversal protection on custom name
	_, err = CopyExample("microservices", tempDest, "../evil", false)
	if err == nil {
		t.Errorf("expected error for path traversal in asName, got nil")
	}
}

func TestDiskExampleOverride(t *testing.T) {
	tempDir := t.TempDir()
	customYaml := `name: Custom Template
directory: ~/Projects/custom
services:
  - name: Custom API
    command: PORT=9090 air
`
	if err := os.WriteFile(filepath.Join(tempDir, "custom.yaml"), []byte(customYaml), 0644); err != nil {
		t.Fatalf("failed to write custom.yaml: %v", err)
	}

	examples, err := GetExamples(tempDir)
	if err != nil {
		t.Fatalf("GetExamples failed: %v", err)
	}

	foundCustom := false
	for _, ex := range examples {
		if ex.Name == "custom" {
			foundCustom = true
			if ex.Title != "Custom Template" {
				t.Errorf("expected title 'Custom Template', got %q", ex.Title)
			}
			if len(ex.Services) != 1 || ex.Services[0] != "Custom API (:9090)" {
				t.Errorf("unexpected services: %v", ex.Services)
			}
		}
	}

	if !foundCustom {
		t.Errorf("custom example from disk not found in GetExamples")
	}
}
