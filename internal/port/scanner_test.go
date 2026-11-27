package port

import (
	"fmt"
	"net"
	"os/exec"
	"testing"
	"time"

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

func TestIsShellOrSystem(t *testing.T) {
	shells := []string{"zsh", "-zsh", "/bin/zsh", "bash", "-bash", "sh", "Terminal", "tmux", "launchd"}
	for _, s := range shells {
		if !IsShellOrSystem(s) {
			t.Errorf("expected %q to be identified as shell or system", s)
		}
	}

	devRunners := []string{"air", "node", "npm", "bun", "python", "python3", "main"}
	for _, r := range devRunners {
		if IsShellOrSystem(r) {
			t.Errorf("expected %q to NOT be identified as shell or system", r)
		}
	}
}

func TestStopPortProcessFamily(t *testing.T) {
	// Pick an available port
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	// Spawn a supervisor process (Python) that launches a child process listening on the port
	cmd := exec.Command("python3", "-c", fmt.Sprintf(`
import subprocess, time
p = subprocess.Popen(["python3", "-c", "import socket, time; s = socket.socket(); s.bind(('127.0.0.1', %d)); s.listen(1); time.sleep(60)"])
time.sleep(60)
`, port))

	if err := cmd.Start(); err != nil {
		t.Skipf("skipping test: python3 not available: %v", err)
	}
	supervisorPID := cmd.Process.Pid
	defer func() {
		_ = cmd.Process.Kill()
	}()

	// Wait up to 3s for child to start listening
	deadline := time.Now().Add(3 * time.Second)
	listening := false
	for time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
		if l, _, _ := CheckPort(port); l {
			listening = true
			break
		}
	}

	if !listening {
		t.Fatalf("child process failed to start listening on port %d", port)
	}

	family := GetProcessFamily(port)
	t.Logf("Process family for port %d: %v (supervisor: %d)", port, family, supervisorPID)

	// Now call StopPort(port)
	if err := StopPort(port); err != nil {
		t.Fatalf("StopPort failed: %v", err)
	}

	// Verify port is no longer listening
	if l, _, _ := CheckPort(port); l {
		t.Errorf("expected port %d to be stopped, but still listening", port)
	}

	// Verify supervisor (parent) was also terminated!
	time.Sleep(200 * time.Millisecond)
	if IsProcessAlive(supervisorPID) {
		t.Errorf("expected supervisor PID %d to be terminated, but still alive", supervisorPID)
	}
}
