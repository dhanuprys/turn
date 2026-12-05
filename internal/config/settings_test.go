package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParsePortRange(t *testing.T) {
	tests := []struct {
		input       string
		expectedMin int
		expectedMax int
		expectError bool
	}{
		{"", DefaultPortMin, DefaultPortMax, false},
		{"20000-29999", 20000, 29999, false},
		{"20000:25000", 20000, 25000, false},
		{"  21000 - 22000  ", 21000, 22000, false},
		{"3000-2000", 0, 0, true},
		{"invalid", 0, 0, true},
		{"0-8080", 0, 0, true},
		{"8080-70000", 0, 0, true},
	}

	for _, tc := range tests {
		min, max, err := ParsePortRange(tc.input)
		if tc.expectError {
			if err == nil {
				t.Errorf("expected error for range %q, got nil", tc.input)
			}
		} else {
			if err != nil {
				t.Errorf("unexpected error for range %q: %v", tc.input, err)
			}
			if min != tc.expectedMin || max != tc.expectedMax {
				t.Errorf("for range %q, expected %d-%d, got %d-%d", tc.input, tc.expectedMin, tc.expectedMax, min, max)
			}
		}
	}
}

func TestLoadSettingsDefault(t *testing.T) {
	tempDir := t.TempDir()
	settings, err := LoadSettings(tempDir)
	if err != nil {
		t.Fatalf("unexpected error loading non-existent settings: %v", err)
	}

	min, max, err := settings.GetPortRange()
	if err != nil {
		t.Fatalf("unexpected error getting port range: %v", err)
	}
	if min != DefaultPortMin || max != DefaultPortMax {
		t.Errorf("expected default range %d-%d, got %d-%d", DefaultPortMin, DefaultPortMax, min, max)
	}

	reserved := settings.GetReservedPorts()
	if len(reserved) == 0 {
		t.Errorf("expected non-empty default reserved ports")
	}
}

func TestLoadSettingsCustom(t *testing.T) {
	tempDir := t.TempDir()
	content := `
port_allocation:
  range: "25000-26000"
  reserved:
    - 25555
    - 25556
`
	if err := os.WriteFile(filepath.Join(tempDir, "settings.yaml"), []byte(content), 0644); err != nil {
		t.Fatalf("failed to write test settings: %v", err)
	}

	settings, err := LoadSettings(tempDir)
	if err != nil {
		t.Fatalf("failed to load settings: %v", err)
	}

	min, max, err := settings.GetPortRange()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if min != 25000 || max != 26000 {
		t.Errorf("expected range 25000-26000, got %d-%d", min, max)
	}

	reserved := settings.GetReservedPorts()
	found55 := false
	for _, p := range reserved {
		if p == 25555 {
			found55 = true
			break
		}
	}
	if !found55 {
		t.Errorf("expected reserved port 25555 to be present in reserved list")
	}

	// Test default auto-update settings
	if !settings.IsAutoUpdateEnabled() {
		t.Errorf("expected auto-update to be enabled by default")
	}
	if settings.GetAutoUpdateIntervalHours() != 24 {
		t.Errorf("expected default interval to be 24h, got %d", settings.GetAutoUpdateIntervalHours())
	}
}

func TestLoadSettingsAutoUpdateCustom(t *testing.T) {
	tempDir := t.TempDir()
	content := `
auto_update:
  enabled: false
  interval_hours: 12
`
	if err := os.WriteFile(filepath.Join(tempDir, "settings.yaml"), []byte(content), 0644); err != nil {
		t.Fatalf("failed to write test settings: %v", err)
	}

	settings, err := LoadSettings(tempDir)
	if err != nil {
		t.Fatalf("failed to load settings: %v", err)
	}

	if settings.IsAutoUpdateEnabled() {
		t.Errorf("expected auto-update to be disabled")
	}
	if settings.GetAutoUpdateIntervalHours() != 12 {
		t.Errorf("expected interval to be 12h, got %d", settings.GetAutoUpdateIntervalHours())
	}
}

func TestLoadSettingsRestrictedPorts(t *testing.T) {
	tempDir := t.TempDir()
	content := `
port_allocation:
  reserved:
    - 25555

restricted_ports:
  - port: 20100
    name: Legacy Billing App
  - port: 20110-20112
    name: Worker Pool
  - 20150
`
	if err := os.WriteFile(filepath.Join(tempDir, "settings.yaml"), []byte(content), 0644); err != nil {
		t.Fatalf("failed to write test settings: %v", err)
	}

	settings, err := LoadSettings(tempDir)
	if err != nil {
		t.Fatalf("failed to load settings: %v", err)
	}

	restricted := settings.GetRestrictedPorts()
	want := map[int]string{
		25555: "reserved",
		20100: "Legacy Billing App",
		20110: "Worker Pool",
		20111: "Worker Pool",
		20112: "Worker Pool",
		20150: "restricted",
	}
	if len(restricted) != len(want) {
		t.Fatalf("got %d restricted ports (%v); want %d (%v)", len(restricted), restricted, len(want), want)
	}
	for p, label := range want {
		if restricted[p] != label {
			t.Errorf("restricted[%d] = %q; want %q", p, restricted[p], label)
		}
	}

	// DefaultReservedPorts must NOT appear in GetRestrictedPorts(), only in GetReservedPorts()
	if _, has3000 := restricted[3000]; has3000 {
		t.Errorf("DefaultReservedPorts (3000) should not appear in GetRestrictedPorts()")
	}
	allReserved := settings.GetReservedPorts()
	found20111 := false
	for _, p := range allReserved {
		if p == 20111 {
			found20111 = true
			break
		}
	}
	if !found20111 {
		t.Errorf("expected expanded restricted port 20111 in GetReservedPorts(), got %v", allReserved)
	}
}

func TestLoadSettingsInvalidRestrictedPort(t *testing.T) {
	tempDir := t.TempDir()
	content := `
restricted_ports:
  - port: "not-a-port"
    name: Broken
`
	if err := os.WriteFile(filepath.Join(tempDir, "settings.yaml"), []byte(content), 0644); err != nil {
		t.Fatalf("failed to write test settings: %v", err)
	}

	if _, err := LoadSettings(tempDir); err == nil {
		t.Fatalf("expected error for invalid restricted_ports entry, got nil")
	}
}
