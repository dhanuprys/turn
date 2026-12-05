package port

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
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

func TestIsDirOrSubdir(t *testing.T) {
	tests := []struct {
		target   string
		parent   string
		expected bool
	}{
		{"/Users/foo/project/sub", "/Users/foo/project", true},
		{"/Users/foo/project", "/Users/foo/project", true},
		{"/Users/foo/other", "/Users/foo/project", false},
		{"/Users/foo/project-extra", "/Users/foo/project", false},
		{"/", "/Users/foo/project", false},
		{"/Users/foo/project", "/", false}, // root parent guarded
		{"/Users/foo/project", "", false},
		{"", "/Users/foo/project", false},
	}

	for _, tt := range tests {
		got := isDirOrSubdir(tt.target, tt.parent)
		if got != tt.expected {
			t.Errorf("isDirOrSubdir(%q, %q) = %v; want %v", tt.target, tt.parent, got, tt.expected)
		}
	}
}

func TestScanWorkspaceWithCollisions(t *testing.T) {
	ws1 := &config.Workspace{
		Key:  "app1",
		Name: "App 1",
		Services: []config.Service{
			{Name: "Web", Port: 29990},
		},
	}
	ws2 := &config.Workspace{
		Key:  "app2",
		Name: "App 2",
		Services: []config.Service{
			{Name: "API", Port: 29990}, // collides with app1
		},
	}

	statuses := ScanWorkspace(ws1, ws2)
	if len(statuses) != 1 {
		t.Fatalf("expected 1 status, got %d", len(statuses))
	}

	if len(statuses[0].Collisions) != 1 || statuses[0].Collisions[0] != "app2" {
		t.Errorf("expected collision with app2, got %v", statuses[0].Collisions)
	}
}

func TestScanWorkspaceDuplicate(t *testing.T) {
	ws := &config.Workspace{
		Key:  "dup-app",
		Name: "Dup App",
		Services: []config.Service{
			{Name: "Web", Port: 29991},
			{Name: "Worker", Port: 29991}, // duplicate inside same workspace
		},
	}

	statuses := ScanWorkspace(ws)
	if len(statuses) != 2 {
		t.Fatalf("expected 2 statuses, got %d", len(statuses))
	}
	if !statuses[0].Duplicate || !statuses[1].Duplicate {
		t.Errorf("expected both statuses to be flagged as Duplicate, got %v and %v",
			statuses[0].Duplicate, statuses[1].Duplicate)
	}
}

func TestPathTokens(t *testing.T) {
	cmd := `node /Users/dhanu/project/server.js --config=/Users/dhanu/project/cfg.json -f "file:///Users/dhanu/project/data.db" --port=3000`
	tokens := pathTokens(cmd)

	expected := []string{
		"/Users/dhanu/project/server.js",
		"/Users/dhanu/project/cfg.json",
		"/Users/dhanu/project/data.db",
	}

	if len(tokens) != len(expected) {
		t.Fatalf("expected %d tokens, got %d: %v", len(expected), len(tokens), tokens)
	}
	for i, exp := range expected {
		if tokens[i] != exp {
			t.Errorf("token %d: expected %q, got %q", i, exp, tokens[i])
		}
	}
}

func TestIsDirOrSubdirHomeGuard(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		t.Skip("skipping home guard test: cannot resolve UserHomeDir")
	}

	// Target is a child of home, but parent is bare home: must be guarded (false)
	target := filepath.Join(home, "DevSpace", "project")
	if isDirOrSubdir(target, home) {
		t.Errorf("expected isDirOrSubdir(target, home) to be false (broad parent guarded), got true")
	}
}

func TestServiceCommandSpecAndArgs(t *testing.T) {
	bin, tokens := serviceCommandSpec("SERVER_PORT=20221 go tool air")
	if bin != "air" || len(tokens) != 0 {
		t.Fatalf("got (%q, %v); want (air, [])", bin, tokens)
	}

	bin, tokens = serviceCommandSpec("php artisan queue:work")
	if bin != "php" || len(tokens) != 2 || tokens[0] != "artisan" || tokens[1] != "queue:work" {
		t.Fatalf("got (%q, %v); want (php, [artisan queue:work])", bin, tokens)
	}

	if !matchesServiceArgs("php artisan queue:work", bin, tokens) {
		t.Errorf("expected php artisan queue:work to match")
	}
	if matchesServiceArgs("php artisan serve --port=20271", bin, tokens) {
		t.Errorf("did not expect php artisan serve to match queue:work")
	}
	if matchesServiceArgs("php artisan reverb:start --port=20273", bin, tokens) {
		t.Errorf("did not expect php artisan reverb:start to match queue:work")
	}
}

func TestFindServicePIDsSharedDirectory(t *testing.T) {
	sharedDir := t.TempDir()

	// Spawn two python3 workers in the exact same directory with distinct args.
	cmdA := exec.Command("python3", "-c", "import time; 'worker_alpha'; time.sleep(30)")
	cmdA.Dir = sharedDir
	if err := cmdA.Start(); err != nil {
		t.Skipf("skipping test: python3 not available: %v", err)
	}
	defer func() { _ = cmdA.Process.Kill() }()

	cmdB := exec.Command("python3", "-c", "import time; 'worker_beta'; time.sleep(30)")
	cmdB.Dir = sharedDir
	if err := cmdB.Start(); err != nil {
		t.Fatalf("failed to start cmdB: %v", err)
	}
	defer func() { _ = cmdB.Process.Kill() }()

	time.Sleep(150 * time.Millisecond)

	snap := NewSnapshot()
	svcAlpha := config.Service{
		Name:      "Worker Alpha",
		Directory: sharedDir,
		Command:   "python3 -c import time; 'worker_alpha'; time.sleep(30)",
	}
	pids := snap.FindServicePIDs(svcAlpha, sharedDir)

	foundAlpha := false
	foundBeta := false
	for _, p := range pids {
		if p == cmdA.Process.Pid {
			foundAlpha = true
		}
		if p == cmdB.Process.Pid {
			foundBeta = true
		}
	}
	if !foundAlpha {
		t.Errorf("expected to find Worker Alpha PID %d in %v", cmdA.Process.Pid, pids)
	}
	if foundBeta {
		t.Errorf("should NOT match sibling Worker Beta PID %d in shared dir", cmdB.Process.Pid)
	}
}

func TestScanWorkspaceAndAllWithRestricted(t *testing.T) {
	ws := &config.Workspace{
		Key:  "billing",
		Name: "Billing",
		Services: []config.Service{
			{Name: "API", Port: 29992},
			{Name: "UI", Port: 29993},
		},
	}
	restricted := map[int]string{
		29992: "Legacy Billing App",
		29994: "Unregistered Cron",
	}

	wsStatuses := ScanWorkspaceWithRestricted(ws, restricted)
	if len(wsStatuses) != 2 {
		t.Fatalf("expected 2 workspace statuses, got %d", len(wsStatuses))
	}
	if !wsStatuses[0].Restricted || wsStatuses[0].RestrictedBy != "Legacy Billing App" {
		t.Errorf("expected port 29992 restricted by 'Legacy Billing App', got %+v", wsStatuses[0])
	}
	if wsStatuses[1].Restricted {
		t.Errorf("did not expect port 29993 to be restricted, got %+v", wsStatuses[1])
	}

	allStatuses, conflicts := ScanAllWithRestricted([]*config.Workspace{ws}, restricted)
	if len(allStatuses) != 3 {
		t.Fatalf("expected 3 ports in global scan (29992, 29993, 29994), got %d", len(allStatuses))
	}
	if len(conflicts) != 1 || conflicts[0].Port != 29992 {
		t.Fatalf("expected 1 conflict on port 29992, got %+v", conflicts)
	}

	var port29994 *PortStatus
	for i := range allStatuses {
		if allStatuses[i].Port == 29994 {
			port29994 = &allStatuses[i]
			break
		}
	}
	if port29994 == nil || !port29994.Restricted || port29994.RestrictedBy != "Unregistered Cron" || len(port29994.Workspaces) != 0 {
		t.Errorf("unexpected unclaimed restricted port status: %+v", port29994)
	}
}
