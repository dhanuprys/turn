package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMigrateLegacyConfigs(t *testing.T) {
	tempDir := t.TempDir()

	// 1. Create legacy files
	wsFile := filepath.Join(tempDir, "legacy-app.yaml")
	if err := os.WriteFile(wsFile, []byte("name: Legacy App\n"), 0644); err != nil {
		t.Fatalf("failed to write legacy-app.yaml: %v", err)
	}

	subDir := filepath.Join(tempDir, "subteam")
	if err := os.MkdirAll(subDir, 0755); err != nil {
		t.Fatalf("failed to create subteam dir: %v", err)
	}
	subFile := filepath.Join(subDir, "app.yaml")
	if err := os.WriteFile(subFile, []byte("name: Sub App\n"), 0644); err != nil {
		t.Fatalf("failed to write sub app: %v", err)
	}

	// 2. Create non-workspace files that should NOT be migrated
	settingsFile := filepath.Join(tempDir, "settings.yaml")
	if err := os.WriteFile(settingsFile, []byte("port_allocation:\n  range: 20000-29999\n"), 0644); err != nil {
		t.Fatalf("failed to write settings.yaml: %v", err)
	}

	stateFile := filepath.Join(tempDir, ".last_update_check")
	if err := os.WriteFile(stateFile, []byte("123456\n"), 0644); err != nil {
		t.Fatalf("failed to write state file: %v", err)
	}

	// 3. Run migration
	migrated, err := MigrateLegacyConfigs(tempDir)
	if err != nil {
		t.Fatalf("MigrateLegacyConfigs failed: %v", err)
	}
	if migrated != 2 {
		t.Errorf("expected 2 migrated items (legacy-app.yaml, subteam/), got %d", migrated)
	}

	// 4. Verify projects directory contents
	expectedApp := filepath.Join(tempDir, "projects", "legacy-app.yaml")
	if _, err := os.Stat(expectedApp); err != nil {
		t.Errorf("expected %s to exist: %v", expectedApp, err)
	}

	expectedSub := filepath.Join(tempDir, "projects", "subteam", "app.yaml")
	if _, err := os.Stat(expectedSub); err != nil {
		t.Errorf("expected %s to exist: %v", expectedSub, err)
	}

	// 5. Verify settings and state files remained in root
	if _, err := os.Stat(settingsFile); err != nil {
		t.Errorf("settings.yaml should remain in root: %v", err)
	}
	if _, err := os.Stat(stateFile); err != nil {
		t.Errorf(".last_update_check should remain in root: %v", err)
	}

	// 6. Verify second migration is a no-op
	migratedSecond, err := MigrateLegacyConfigs(tempDir)
	if err != nil {
		t.Fatalf("second MigrateLegacyConfigs failed: %v", err)
	}
	if migratedSecond != 0 {
		t.Errorf("expected 0 migrated on second run, got %d", migratedSecond)
	}
}
