package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"activator/internal/config"
)

func TestGenerateSnippet(t *testing.T) {
	ws := &config.Workspace{
		Name:      "Test Project",
		Key:       "test-proj",
		Directory: "~/Projects/test-proj",
		Docker:    []string{"postgres17", "redis"},
		Services: []config.Service{
			{
				Name:      "API Server",
				Directory: "backend",
				Command:   "go run main.go",
				Port:      20250,
			},
			{
				Name:      "Frontend",
				Directory: "frontend",
				Command:   "npm run dev",
				Port:      20251,
			},
		},
	}

	snippet := GenerateSnippet(ws)

	if !strings.Contains(snippet, "<!-- turn:start -->") {
		t.Errorf("expected snippet to have start tag")
	}
	if !strings.Contains(snippet, "<!-- turn:end -->") {
		t.Errorf("expected snippet to have end tag")
	}
	if !strings.Contains(snippet, "`test-proj`") {
		t.Errorf("expected snippet to contain workspace key")
	}
	if !strings.Contains(snippet, "turn on test-proj") {
		t.Errorf("expected snippet to contain boot command")
	}
	if !strings.Contains(snippet, "`:20250`") {
		t.Errorf("expected snippet to contain port 20250")
	}
	if !strings.Contains(snippet, "`postgres17`") {
		t.Errorf("expected snippet to contain postgres17")
	}
}

func TestWriteOrUpdateSnippetFile(t *testing.T) {
	tempDir := t.TempDir()
	targetFile := filepath.Join(tempDir, "AGENTS.md")

	snippet1 := "<!-- turn:start -->\nVersion 1\n<!-- turn:end -->\n"
	snippet2 := "<!-- turn:start -->\nVersion 2\n<!-- turn:end -->\n"

	// 1. Initial write to new file
	if err := WriteOrUpdateSnippetFile(targetFile, snippet1); err != nil {
		t.Fatalf("failed initial write: %v", err)
	}

	data, _ := os.ReadFile(targetFile)
	if string(data) != snippet1 {
		t.Errorf("expected initial content to match snippet1, got: %s", string(data))
	}

	// 2. Add some existing user documentation
	userDoc := "# My Project\n\nSome guidelines here.\n\n" + snippet1 + "\n## Additional notes\nMore text here."
	if err := os.WriteFile(targetFile, []byte(userDoc), 0644); err != nil {
		t.Fatalf("failed writing user doc: %v", err)
	}

	// 3. Update with snippet2
	if err := WriteOrUpdateSnippetFile(targetFile, snippet2); err != nil {
		t.Fatalf("failed updating snippet: %v", err)
	}

	updatedData, _ := os.ReadFile(targetFile)
	updatedStr := string(updatedData)

	if strings.Contains(updatedStr, "Version 1") {
		t.Errorf("expected Version 1 to be replaced")
	}
	if !strings.Contains(updatedStr, "Version 2") {
		t.Errorf("expected Version 2 to be present")
	}
	if !strings.Contains(updatedStr, "# My Project") {
		t.Errorf("expected user doc header to be preserved")
	}
	if !strings.Contains(updatedStr, "## Additional notes") {
		t.Errorf("expected user doc footer to be preserved")
	}

	// 4. Append to file without turn tags
	fileNoTags := filepath.Join(tempDir, "DOCS.md")
	if err := os.WriteFile(fileNoTags, []byte("# Just docs\n"), 0644); err != nil {
		t.Fatalf("failed to write docs: %v", err)
	}
	if err := WriteOrUpdateSnippetFile(fileNoTags, snippet2); err != nil {
		t.Fatalf("failed appending to docs: %v", err)
	}
	dataAppended, _ := os.ReadFile(fileNoTags)
	if !strings.Contains(string(dataAppended), "# Just docs") || !strings.Contains(string(dataAppended), "Version 2") {
		t.Errorf("failed append verification: %s", string(dataAppended))
	}
}
