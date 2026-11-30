package launcher

import (
	"strings"
	"testing"
)

func TestBuildShellCommand(t *testing.T) {
	cmd := BuildShellCommand("Test Service", "/path/to/dir", "npm run dev", map[string]string{
		"PORT":         "3000",
		"MALICIOUS;RM": "true", // invalid env key should be skipped
	})

	expectedPrefix := "cd '/path/to/dir' && printf '\\033]1;%s\\007' 'Test Service' && clear &&"
	if !strings.HasPrefix(cmd, expectedPrefix) {
		t.Errorf("expected command to start with %q, got %q", expectedPrefix, cmd)
	}

	if !strings.Contains(cmd, `PORT='3000' npm run dev`) {
		t.Errorf("expected env var and command, got %q", cmd)
	}

	if strings.Contains(cmd, "MALICIOUS") {
		t.Errorf("expected invalid env key to be skipped, got %q", cmd)
	}
}

func TestBuildAppleScript(t *testing.T) {
	tabs := []TabCommand{
		{
			Title:        "Tab 1",
			Directory:    "/tmp/dir1",
			Command:      "cmd1",
			ShellCommand: "cd '/tmp/dir1' && clear && cmd1",
		},
		{
			Title:        "Tab 2",
			Directory:    "/tmp/dir2",
			Command:      "cmd2",
			ShellCommand: "cd '/tmp/dir2' && clear && cmd2",
		},
	}

	// Test newWindow = false
	scriptTab := BuildAppleScript(tabs, false)
	if !strings.Contains(scriptTab, `tell application "Terminal"`) {
		t.Errorf("missing Terminal block")
	}
	if !strings.Contains(scriptTab, `keystroke "t" using command down`) {
		t.Errorf("expected keystroke t for new tab")
	}
	if !strings.Contains(scriptTab, `in selected tab of front window`) {
		t.Errorf("expected front window tab targeting")
	}

	// Test newWindow = true
	scriptWin := BuildAppleScript(tabs, true)
	if !strings.Contains(scriptWin, `do script "cd '/tmp/dir1' && clear && cmd1"`) {
		t.Errorf("expected dedicated window do script for first tab")
	}
}
