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
		{Port: 8081, Listening: true, IsSelf: false, PID: 1234, ProcessName: "node", Services: []string{"API"}},
		{Port: 8082, Listening: true, IsSelf: true, PID: 5678, ProcessName: "go", Services: []string{"Worker"}},
	}

	PrintCheck(&buf, ws, statuses)
	out := buf.String()

	if !strings.Contains(out, ":8080") || !strings.Contains(out, "FREE") {
		t.Errorf("expected :8080 FREE in output, got %s", out)
	}
	if !strings.Contains(out, ":8081") || !strings.Contains(out, "CONFLICT") {
		t.Errorf("expected :8081 CONFLICT in output, got %s", out)
	}
	if !strings.Contains(out, ":8082") || !strings.Contains(out, "RUNNING") {
		t.Errorf("expected :8082 RUNNING in output, got %s", out)
	}
}

func TestPrintCheckAllRunning(t *testing.T) {
	var buf bytes.Buffer
	ws := &config.Workspace{Key: "running-ws", Name: "Running Workspace"}
	statuses := []port.PortStatus{
		{Port: 8080, Listening: true, IsSelf: true, PID: 1234, ProcessName: "node", Services: []string{"Web"}},
	}

	PrintCheck(&buf, ws, statuses)
	out := buf.String()

	if !strings.Contains(out, "RUNNING") {
		t.Errorf("expected RUNNING in output, got %s", out)
	}
	if !strings.Contains(out, "running and healthy") {
		t.Errorf("expected 'running and healthy' summary, got %s", out)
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
