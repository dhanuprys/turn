package uninstaller

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCleanShellConfigFile(t *testing.T) {
	tempDir := t.TempDir()
	rcFile := filepath.Join(tempDir, ".zshrc")

	initialContent := `# User custom aliases
alias gs="git status"
export FOO="bar"

# Turn shell integration
eval "$($HOME/DevSpace/activator/bin/turn init 2>/dev/null)" || true

# Another tool
export PATH="$HOME/bin:$PATH"
`
	if err := os.WriteFile(rcFile, []byte(initialContent), 0644); err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	// 1. Dry run should report changes but not modify file
	modified, removed, err := CleanShellConfigFile(rcFile, true)
	if err != nil {
		t.Fatalf("unexpected error in dry-run: %v", err)
	}
	if !modified {
		t.Errorf("expected modified to be true in dry-run")
	}
	if len(removed) == 0 {
		t.Errorf("expected removed lines, got none")
	}

	contentAfterDryRun, _ := os.ReadFile(rcFile)
	if string(contentAfterDryRun) != initialContent {
		t.Errorf("dry run should not modify file content")
	}

	// 2. Real execution should remove Turn lines
	modified, removed, err = CleanShellConfigFile(rcFile, false)
	if err != nil {
		t.Fatalf("unexpected error in real execution: %v", err)
	}
	if !modified {
		t.Errorf("expected modified to be true")
	}
	if len(removed) == 0 {
		t.Errorf("expected removed lines, got none")
	}

	contentAfterReal, _ := os.ReadFile(rcFile)
	str := string(contentAfterReal)
	if strings.Contains(str, "turn init") {
		t.Errorf("file still contains 'turn init':\n%s", str)
	}
	if !strings.Contains(str, "alias gs=\"git status\"") {
		t.Errorf("unrelated alias was removed:\n%s", str)
	}
	if !strings.Contains(str, "export FOO=\"bar\"") {
		t.Errorf("unrelated export was removed:\n%s", str)
	}

	// 3. Second run should find nothing to clean
	modified, _, err = CleanShellConfigFile(rcFile, false)
	if err != nil {
		t.Fatalf("unexpected error on second run: %v", err)
	}
	if modified {
		t.Errorf("expected modified to be false when file is already clean")
	}
}

func TestUninstallDryRun(t *testing.T) {
	opts := Options{
		Purge:  true,
		Yes:    true,
		DryRun: true,
	}

	err := Uninstall(opts)
	if err != nil {
		t.Fatalf("Uninstall dry-run failed: %v", err)
	}
}
