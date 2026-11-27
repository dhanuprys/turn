package ui

import (
	"bytes"
	"strings"
	"testing"

	"activator/internal/config"
	"activator/internal/port"
)

func TestPrintList(t *testing.T) {
	var buf bytes.Buffer
	workspaces := []*config.Workspace{
		{Key: "aquafish", Name: "Aquafish"},
		{Key: "stemsifast/all", Name: "STEMSIFAST AIO"},
	}

	PrintList(&buf, workspaces)
	out := buf.String()

	if !strings.Contains(out, "Available Workspaces:") {
		t.Errorf("expected header 'Available Workspaces:', got %s", out)
	}
	if !strings.Contains(out, "aquafish") {
		t.Errorf("expected 'aquafish' in output, got %s", out)
	}
	if !strings.Contains(out, "stemsifast/all") {
		t.Errorf("expected 'stemsifast/all' in output, got %s", out)
	}
}

func TestPrintCheck(t *testing.T) {
	var buf bytes.Buffer
	ws := &config.Workspace{Key: "test", Name: "Test Workspace"}
	statuses := []port.PortStatus{
		{Port: 8080, Listening: false, Services: []string{"Web"}},
		{Port: 8081, Listening: true, PID: 1234, ProcessName: "node", Services: []string{"API"}},
	}

	PrintCheck(&buf, ws, statuses)
	out := buf.String()

	if !strings.Contains(out, "Port 8080 FREE") {
		t.Errorf("expected Port 8080 FREE in output, got %s", out)
	}
	if !strings.Contains(out, "Port 8081 IN USE") {
		t.Errorf("expected Port 8081 IN USE in output, got %s", out)
	}
}

func TestPrintPortsTable(t *testing.T) {
	var buf bytes.Buffer
	ports := []port.PortStatus{
		{Port: 20220, Listening: false, Workspaces: []string{"exstem"}, Services: []string{"UI"}},
		{Port: 20240, Listening: false, Workspaces: []string{"itekes", "lapakita"}, Services: []string{"Backend", "UI"}},
	}
	conflicts := []port.Conflict{
		{Port: 20240, Workspaces: []string{"itekes", "lapakita"}, Services: []string{"Backend", "UI"}},
	}

	PrintPortsTable(&buf, ports, conflicts, 2)
	out := buf.String()

	if !strings.Contains(out, "Global Port Allocation & Conflict Map") {
		t.Errorf("expected header in output, got %s", out)
	}
	if !strings.Contains(out, ":20220") {
		t.Errorf("expected :20220 in output, got %s", out)
	}
	if !strings.Contains(out, ":20240") {
		t.Errorf("expected :20240 in output, got %s", out)
	}
	if !strings.Contains(out, "1 port conflict(s) detected") {
		t.Errorf("expected conflict warning, got %s", out)
	}
}
