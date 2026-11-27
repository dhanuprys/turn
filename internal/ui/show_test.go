package ui

import (
	"bytes"
	"strings"
	"testing"

	"activator/internal/config"
)

func TestFormatYAMLLine(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		contains string
	}{
		{
			name:     "comment line",
			input:    "# this is a comment",
			contains: "# this is a comment",
		},
		{
			name:     "key with number",
			input:    "  port: 20261",
			contains: "20261",
		},
		{
			name:     "bullet list item",
			input:    "  - postgres17",
			contains: "postgres17",
		},
		{
			name:     "service name line",
			input:    "  - name: Backend API",
			contains: "Backend API",
		},
		{
			name:     "empty line",
			input:    "",
			contains: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := formatYAMLLine(tt.input)
			clean := StripANSI(res)
			if tt.contains != "" && !strings.Contains(clean, tt.contains) {
				t.Errorf("expected %q in formatted output, got %q", tt.contains, clean)
			}
		})
	}
}

func TestPrintWorkspaceShow(t *testing.T) {
	ws := &config.Workspace{
		Key:        "test-app",
		Name:       "Test Application",
		ConfigPath: "/Users/test/.config/turn/projects/test-app.yaml",
		Directory:  "/Users/test/projects/test-app",
		Docker:     []string{"postgres17", "redis"},
		Services: []config.Service{
			{
				Name:    "API Server",
				Command: "PORT=8080 air",
				Port:    8080,
			},
			{
				Name:    "Frontend",
				Command: "npm run dev",
				Port:    3000,
			},
		},
	}

	rawYAML := `name: Test Application
directory: ~/projects/test-app
docker:
  - postgres17
  - redis
services:
  - name: API Server
    command: PORT=8080 air
    port: 8080
  - name: Frontend
    command: npm run dev
    port: 3000
`

	var buf bytes.Buffer
	PrintWorkspaceShow(&buf, ws, rawYAML)

	out := buf.String()
	clean := StripANSI(out)

	if !strings.Contains(clean, "test-app") {
		t.Errorf("expected output to contain workspace key 'test-app'")
	}
	if !strings.Contains(clean, "Test Application") {
		t.Errorf("expected output to contain workspace name 'Test Application'")
	}
	if !strings.Contains(clean, "8080") {
		t.Errorf("expected output to contain port '8080'")
	}
	if !strings.Contains(clean, "postgres17") {
		t.Errorf("expected output to contain docker 'postgres17'")
	}
	if !strings.Contains(clean, "1 │") {
		t.Errorf("expected line number '1 │' in yaml display")
	}
}
