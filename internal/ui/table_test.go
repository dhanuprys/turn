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

	PrintList(&buf, workspaces, false)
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

func TestPrintListWithValidation(t *testing.T) {
	var buf bytes.Buffer
	workspaces := []*config.Workspace{
		{Key: "ok-ws", Name: "OK Workspace", Directory: t.TempDir()},
		{Key: "missing-ws", Name: "Missing Workspace", Directory: "/__turn_validate_test_missing_dir__"},
		{Key: "unset-ws", Name: "Unset Workspace"},
	}

	PrintList(&buf, workspaces, true)
	out := buf.String()

	if !strings.Contains(out, "MISSING") {
		t.Errorf("expected MISSING directory status in output, got %s", out)
	}
	if !strings.Contains(out, "EXISTS") {
		t.Errorf("expected EXISTS directory status in output, got %s", out)
	}
	if !strings.Contains(out, "<unset>") {
		t.Errorf("expected <unset> directory status in output, got %s", out)
	}
	if !strings.Contains(out, "WORKSPACES WITH MISSING OR INVALID DIRECTORIES") {
		t.Errorf("expected missing-directory summary in output, got %s", out)
	}
	if !strings.Contains(out, "missing-ws") {
		t.Errorf("expected missing-ws flagged in output, got %s", out)
	}
	if !strings.Contains(out, "unset-ws") {
		t.Errorf("expected unset-ws flagged in output, got %s", out)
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

func TestPrintPortsTableRunningAndForeign(t *testing.T) {
	var buf bytes.Buffer
	ports := []port.PortStatus{
		{
			Port:           20000,
			Listening:      true,
			IsSelf:         true,
			OwnerWorkspace: "badhi",
			PID:            36105,
			ProcessName:    "node",
			Workspaces:     []string{"badhi"},
			Services:       []string{"Web"},
		},
		{
			Port:        20001,
			Listening:   true,
			IsSelf:      false,
			PID:         99999,
			ProcessName: "rogue",
			Workspaces:  []string{"badhi"},
			Services:    []string{"API"},
		},
		{
			Port:       20002,
			Listening:  false,
			Duplicate:  true,
			Workspaces: []string{"badhi"},
			Services:   []string{"Worker"},
		},
	}

	PrintPortsTable(&buf, ports, nil, 1)
	out := buf.String()

	if !strings.Contains(out, "● RUNNING") {
		t.Errorf("expected ● RUNNING in output, got %s", out)
	}
	if !strings.Contains(out, "✖ FOREIGN") {
		t.Errorf("expected ✖ FOREIGN in output, got %s", out)
	}
	if !strings.Contains(out, "⚠ DUPLICATE") {
		t.Errorf("expected ⚠ DUPLICATE in output, got %s", out)
	}
	if !strings.Contains(out, "1 own / 1 foreign") {
		t.Errorf("expected metrics to show own/foreign split, got %s", out)
	}
}

func TestPrintStopWithSkipped(t *testing.T) {
	var buf bytes.Buffer
	ws := &config.Workspace{Key: "myws", Name: "My Workspace"}

	result := port.StopResult{
		Stopped: 2,
		Skipped: []port.PortStatus{
			{Port: 8080, PID: 1234, ProcessName: "nginx", Services: []string{"Web"}},
		},
	}

	PrintStop(&buf, ws, result)
	out := buf.String()

	if !strings.Contains(out, "Stopped 2 service process(es)") {
		t.Errorf("expected stopped count, got %s", out)
	}
	if !strings.Contains(out, "Skipped 1 port(s)") {
		t.Errorf("expected skipped warning, got %s", out)
	}
	if !strings.Contains(out, "--force") {
		t.Errorf("expected --force tip in output, got %s", out)
	}
}

func TestPrintCheckPortless(t *testing.T) {
	var buf bytes.Buffer
	ws := &config.Workspace{Key: "aquafish", Name: "Aquafish", TotalServices: 6, Services: []config.Service{{Name: "AquaFish Worker"}}}
	statuses := []port.PortStatus{
		{Port: 0, Listening: false, Services: []string{"AquaFish Worker"}},
	}

	PrintCheck(&buf, ws, statuses)
	out := buf.String()

	if !strings.Contains(out, "STOPPED") || !strings.Contains(out, "no port") {
		t.Errorf("expected STOPPED / no port for portless service, got %s", out)
	}
	if !strings.Contains(out, "1 of 6 service(s)") {
		t.Errorf("expected filter count in header, got %s", out)
	}
	if !strings.Contains(out, "portless service(s)") {
		t.Errorf("expected portless summary message, got %s", out)
	}
}

func TestPrintCheckAndPortsWithRestricted(t *testing.T) {
	var checkBuf bytes.Buffer
	ws := &config.Workspace{Key: "billing", Name: "Billing"}
	statuses := []port.PortStatus{
		{Port: 20100, Listening: false, Restricted: true, RestrictedBy: "Legacy Billing App", Services: []string{"API"}},
	}
	PrintCheck(&checkBuf, ws, statuses)
	checkOut := checkBuf.String()
	if !strings.Contains(checkOut, "RESTRICTED") || !strings.Contains(checkOut, "Legacy Billing App") {
		t.Errorf("expected RESTRICTED and Legacy Billing App in PrintCheck, got %s", checkOut)
	}
	if !strings.Contains(checkOut, "settings.yaml") {
		t.Errorf("expected settings.yaml note in PrintCheck, got %s", checkOut)
	}

	var portsBuf bytes.Buffer
	ports := []port.PortStatus{
		{
			Port:         20100,
			Listening:    false,
			Restricted:   true,
			RestrictedBy: "Legacy Billing App",
			Workspaces:   []string{"billing"},
			Services:     []string{"API"},
		},
		{
			Port:         20150,
			Listening:    false,
			Restricted:   true,
			RestrictedBy: "External Service",
		},
	}
	conflicts := []port.Conflict{
		{Port: 20100, Workspaces: []string{"billing", "restricted"}, Services: []string{"API", "Legacy Billing App"}},
	}
	PrintPortsTable(&portsBuf, ports, conflicts, 1)
	portsOut := portsBuf.String()
	if !strings.Contains(portsOut, "COLLISION (2)") {
		t.Errorf("expected COLLISION (2) for workspace+restricted port, got %s", portsOut)
	}
	if !strings.Contains(portsOut, "RESTRICTED") || !strings.Contains(portsOut, "[restricted]") {
		t.Errorf("expected RESTRICTED and [restricted] in PrintPortsTable, got %s", portsOut)
	}
}
