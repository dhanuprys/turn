package port

import (
	"net"
	"testing"

	"activator/internal/config"
)

func TestCheckPort(t *testing.T) {
	// Start an ephemeral listener on loopback
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	defer ln.Close()

	port := ln.Addr().(*net.TCPAddr).Port

	listening, pid, proc := CheckPort(port)
	if !listening {
		t.Errorf("expected port %d to be listening, got false", port)
	}
	t.Logf("Port %d listening: %v, pid: %d, proc: %q", port, listening, pid, proc)

	// An unused port should return false
	_ = ln.Close()
	listeningAfter, _, _ := CheckPort(port)
	if listeningAfter {
		t.Errorf("expected port %d to not be listening after close, got true", port)
	}
}

func TestScanAllConflicts(t *testing.T) {
	ws1 := &config.Workspace{
		Key:  "ws1",
		Name: "Workspace 1",
		Services: []config.Service{
			{Name: "API 1", Port: 9001},
			{Name: "Web 1", Port: 9002},
		},
	}
	ws2 := &config.Workspace{
		Key:  "ws2",
		Name: "Workspace 2",
		Services: []config.Service{
			{Name: "API 2", Port: 9001}, // conflict on 9001
			{Name: "Web 2", Port: 9003},
		},
	}

	workspaces := []*config.Workspace{ws1, ws2}
	statuses, conflicts := ScanAll(workspaces)

	if len(statuses) != 3 {
		t.Fatalf("expected 3 ports, got %d", len(statuses))
	}

	if len(conflicts) != 1 {
		t.Fatalf("expected 1 conflict, got %d", len(conflicts))
	}

	if conflicts[0].Port != 9001 {
		t.Errorf("expected conflict on port 9001, got %d", conflicts[0].Port)
	}

	if len(conflicts[0].Workspaces) != 2 {
		t.Errorf("expected 2 workspaces in conflict, got %d", len(conflicts[0].Workspaces))
	}
}
