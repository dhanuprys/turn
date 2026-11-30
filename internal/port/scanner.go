package port

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"activator/internal/config"
)

// PortStatus contains the runtime status of a specific TCP port.
type PortStatus struct {
	Port        int
	Listening   bool
	PID         int
	ProcessName string
	IsSelf      bool     // True if the listening process belongs to this workspace
	Collisions  []string // Other workspaces that configure this same port
	Workspaces  []string
	Services    []string
}

// Conflict represents a port configured across multiple workspaces.
type Conflict struct {
	Port       int
	Workspaces []string
	Services   []string
}

// CheckPort probes whether a TCP port is currently listening, and if so,
// resolves its PID and process name.
func CheckPort(port int) (listening bool, pid int, processName string) {
	if port <= 0 || port > 65535 {
		return false, 0, ""
	}

	// 1. Concurrent TCP dial check for IPv4 and IPv6 loopback
	target4 := fmt.Sprintf("127.0.0.1:%d", port)
	conn, err := net.DialTimeout("tcp", target4, 30*time.Millisecond)
	if err == nil {
		listening = true
		_ = conn.Close()
	} else {
		target6 := fmt.Sprintf("[::1]:%d", port)
		conn6, err6 := net.DialTimeout("tcp", target6, 30*time.Millisecond)
		if err6 == nil {
			listening = true
			_ = conn6.Close()
		}
	}

	// 2. If listening, query PID and process name via lsof and ps
	if listening {
		pids := GetPortPIDs(port)
		if len(pids) > 0 {
			pid = pids[0]
			processName = GetProcessName(pid)
		}
	}

	return listening, pid, processName
}

// GetParentInfo retrieves the parent PID and executable name of a given PID.
func GetParentInfo(pid int) (int, string) {
	if pid <= 1 {
		return 0, ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ps", "-p", strconv.Itoa(pid), "-o", "ppid=,comm=")
	out, err := cmd.Output()
	if err != nil {
		return 0, ""
	}
	raw := strings.TrimSpace(string(out))
	fields := strings.Fields(raw)
	if len(fields) >= 2 {
		ppid, err := strconv.Atoi(fields[0])
		if err == nil {
			return ppid, filepath.Base(fields[1])
		}
	} else if len(fields) == 1 {
		ppid, err := strconv.Atoi(fields[0])
		if err == nil {
			return ppid, ""
		}
	}
	return 0, ""
}

// IsShellOrSystem returns true if the command name corresponds to an interactive shell,
// terminal emulator, toolchain runner, or system manager that should not be terminated when stopping a service.
func IsShellOrSystem(comm string) bool {
	base := filepath.Base(comm)
	base = strings.TrimPrefix(base, "-")
	baseLower := strings.ToLower(base)

	if strings.HasSuffix(baseLower, ".test") || baseLower == "go" || baseLower == "turn" || baseLower == "activator" {
		return true
	}

	switch baseLower {
	case "zsh", "bash", "sh", "fish", "csh", "tcsh", "ksh",
		"login", "sshd", "terminal", "iterm2", "tmux", "screen",
		"alacritty", "kitty", "wezterm", "ghostty",
		"launchd", "systemd", "init",
		"opencode", "opencode-pty", "agy-ide", "code", "cursor",
		"sudo", "su":
		return true
	}
	return false
}

// GetAncestors traces upwards from a PID to find all non-shell supervisor/runner
// processes (e.g. air, npm, node, uvicorn, python, cargo-watch) up to the shell.
func GetAncestors(pid int) []int {
	var ancestors []int
	curr := pid
	myPID := os.Getpid()
	myPPID := os.Getppid()
	seen := map[int]bool{pid: true, 0: true, 1: true, myPID: true, myPPID: true}

	for curr > 1 {
		ppid, comm := GetParentInfo(curr)
		if ppid <= 1 || seen[ppid] || ppid == myPID || ppid == myPPID {
			break
		}
		if IsShellOrSystem(comm) {
			break
		}
		seen[ppid] = true
		ancestors = append(ancestors, ppid)
		curr = ppid
	}
	return ancestors
}

// GetDescendants recursively finds all child and grandchild PIDs spawned by a parent PID.
// Uses a visited map to guard against loops or PID reuse.
func GetDescendants(pid int) []int {
	return getDescendantsVisited(pid, make(map[int]bool))
}

func getDescendantsVisited(pid int, seen map[int]bool) []int {
	if pid <= 1 || seen[pid] {
		return nil
	}
	seen[pid] = true

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "pgrep", "-P", strconv.Itoa(pid))
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var res []int
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if p, err := strconv.Atoi(line); err == nil && p > 1 && !seen[p] {
			res = append(res, p)
			res = append(res, getDescendantsVisited(p, seen)...)
		}
	}
	return res
}

// GetProcessFamily returns all PIDs associated with a listening port:
// the direct listening PID(s), their supervisor/runner ancestors (such as air, npm, go),
// and any child worker processes spawned by them.
func GetProcessFamily(port int) []int {
	directPIDs := GetPortPIDs(port)
	if len(directPIDs) == 0 {
		return nil
	}

	seen := make(map[int]bool)
	var allPIDs []int

	addPID := func(p int) {
		if p > 1 && !seen[p] {
			seen[p] = true
			allPIDs = append(allPIDs, p)
		}
	}

	for _, pid := range directPIDs {
		addPID(pid)

		// 1. Trace upwards for supervisor/runner ancestors (e.g. air, npm, go tool air)
		ancestors := GetAncestors(pid)
		for _, a := range ancestors {
			addPID(a)
			// Also collect any sibling/child workers spawned by the supervisor
			for _, d := range GetDescendants(a) {
				addPID(d)
			}
		}

		// 2. Trace downwards for any child workers
		for _, d := range GetDescendants(pid) {
			addPID(d)
		}
	}

	return allPIDs
}

// FindProcessByCommandAndCwd finds processes whose base command matches commName and
// whose current working directory matches targetDir. Useful to clean up watcher supervisors
// (like air) when the port is not listening or after a compilation crash.
// Guards against scanning root or broad system directories.
func FindProcessByCommandAndCwd(commName string, targetDir string) []int {
	if commName == "" || targetDir == "" {
		return nil
	}
	cleanTarget := filepath.Clean(targetDir)
	if !filepath.IsAbs(cleanTarget) {
		return nil
	}

	// Safety: prevent matching root, system dirs, or bare home directory
	home, _ := os.UserHomeDir()
	cleanHome := ""
	if home != "" {
		cleanHome = filepath.Clean(home)
	}
	if cleanTarget == "/" || cleanTarget == "/Users" || cleanTarget == "/home" ||
		cleanTarget == "/tmp" || cleanTarget == "/var" || cleanTarget == "/private" ||
		(cleanHome != "" && cleanTarget == cleanHome) {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "lsof", "-a", "-d", "cwd", "-c", commName, "-F", "pn")
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var (
		curPID int
		pids   []int
	)
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if strings.HasPrefix(line, "p") {
			curPID, _ = strconv.Atoi(line[1:])
		} else if strings.HasPrefix(line, "n") && curPID > 1 {
			dir := filepath.Clean(line[1:])
			if dir == cleanTarget {
				pids = append(pids, curPID)
			}
		}
	}
	return pids
}

// GetPortPIDs returns all PIDs currently listening on a TCP port.
func GetPortPIDs(port int) []int {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "lsof", "-nP", fmt.Sprintf("-tiTCP:%d", port), "-sTCP:LISTEN")
	out, err := cmd.Output()
	if err != nil {
		return nil
	}

	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	var pids []int
	seen := make(map[int]bool)
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if p, err := strconv.Atoi(line); err == nil && p > 0 {
			if !seen[p] {
				seen[p] = true
				pids = append(pids, p)
			}
		}
	}
	return pids
}

// GetProcessName retrieves the base command name of a PID.
func GetProcessName(pid int) string {
	if pid <= 0 {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ps", "-p", strconv.Itoa(pid), "-o", "comm=")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	raw := strings.TrimSpace(string(out))
	return filepath.Base(raw)
}

// GetProcessCwd retrieves the current working directory of a PID via lsof.
func GetProcessCwd(pid int) string {
	if pid <= 1 {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "lsof", "-a", "-d", "cwd", "-p", strconv.Itoa(pid), "-F", "n")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if strings.HasPrefix(line, "n") {
			return filepath.Clean(strings.TrimPrefix(line, "n"))
		}
	}
	return ""
}

// GetProcessCommPath retrieves the executable path of a PID via ps.
func GetProcessCommPath(pid int) string {
	if pid <= 1 {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ps", "-p", strconv.Itoa(pid), "-o", "comm=")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// isDirOrSubdir returns true if target is equal to parent or a subdirectory inside parent.
func isDirOrSubdir(target, parent string) bool {
	if target == "" || parent == "" {
		return false
	}
	target = filepath.Clean(target)
	parent = filepath.Clean(parent)

	// Guard against root or broad system directories
	if parent == "/" || parent == "/Users" || parent == "/home" || parent == "/tmp" || parent == "/var" {
		return false
	}

	if target == parent {
		return true
	}
	rel, err := filepath.Rel(parent, target)
	if err != nil {
		return false
	}
	return !strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel)
}

// IsProcessInDirectory checks if a process (or its executable) is located within the target directory.
func IsProcessInDirectory(pid int, dir string) bool {
	if pid <= 1 || dir == "" {
		return false
	}
	cleanDir := filepath.Clean(dir)

	// 1. Check CWD via lsof
	cwd := GetProcessCwd(pid)
	if cwd != "" && isDirOrSubdir(cwd, cleanDir) {
		return true
	}

	// 2. Check binary path via ps
	comm := GetProcessCommPath(pid)
	if comm != "" && isDirOrSubdir(filepath.Dir(comm), cleanDir) {
		return true
	}

	return false
}

// IsPortOwnedByService checks if any process in the port's process family
// is running inside the service directory or workspace directory.
func IsPortOwnedByService(port int, svcDir string, wsDir string) bool {
	pids := GetProcessFamily(port)
	if len(pids) == 0 {
		pids = GetPortPIDs(port)
	}
	for _, pid := range pids {
		if (svcDir != "" && IsProcessInDirectory(pid, svcDir)) ||
			(wsDir != "" && IsProcessInDirectory(pid, wsDir)) {
			return true
		}
	}
	return false
}

// ScanWorkspace scans all ports associated with a single workspace.
// If allWorkspaces is provided, it detects cross-workspace port collisions.
// For listening ports, it verifies whether the process belongs to this workspace (IsSelf).
func ScanWorkspace(ws *config.Workspace, allWorkspaces ...*config.Workspace) []PortStatus {
	// Build collision map if other workspaces are provided
	collisions := make(map[int][]string)
	for _, other := range allWorkspaces {
		if other.Key == ws.Key {
			continue
		}
		for _, svc := range other.Services {
			if svc.Port > 0 {
				collisions[svc.Port] = append(collisions[svc.Port], other.Key)
			}
		}
	}

	var statuses []PortStatus
	for _, svc := range ws.Services {
		if svc.Port <= 0 {
			continue
		}
		listening, pid, proc := CheckPort(svc.Port)
		isSelf := false
		if listening {
			isSelf = IsPortOwnedByService(svc.Port, svc.Directory, ws.Directory)
		}

		otherWs := collisions[svc.Port]

		statuses = append(statuses, PortStatus{
			Port:        svc.Port,
			Listening:   listening,
			PID:         pid,
			ProcessName: proc,
			IsSelf:      isSelf,
			Collisions:  otherWs,
			Workspaces:  append([]string{ws.Key}, otherWs...),
			Services:    []string{svc.Name},
		})
	}
	return statuses
}

type portInfo struct {
	port       int
	workspaces []string
	services   []string
}

// ScanAll builds a global port map across all workspaces, probes their listening status,
// and identifies conflicts (ports configured across multiple workspaces).
func ScanAll(workspaces []*config.Workspace) ([]PortStatus, []Conflict) {
	portMap := make(map[int]*portInfo)
	var ports []int

	for _, ws := range workspaces {
		for _, svc := range ws.Services {
			if svc.Port <= 0 {
				continue
			}
			p := svc.Port
			info, exists := portMap[p]
			if !exists {
				info = &portInfo{port: p}
				portMap[p] = info
				ports = append(ports, p)
			}

			// Add workspace if not already present
			wsFound := false
			for _, w := range info.workspaces {
				if w == ws.Key {
					wsFound = true
					break
				}
			}
			if !wsFound {
				info.workspaces = append(info.workspaces, ws.Key)
			}
			info.services = append(info.services, svc.Name)
		}
	}

	sort.Ints(ports)

	// Probe ports concurrently with bounded concurrency to prevent socket/FD exhaustion
	statuses := make([]PortStatus, len(ports))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 32)

	for i, p := range ports {
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int, port int) {
			defer func() {
				<-sem
				wg.Done()
			}()
			info := portMap[port]
			listening, pid, proc := CheckPort(port)
			statuses[idx] = PortStatus{
				Port:        port,
				Listening:   listening,
				PID:         pid,
				ProcessName: proc,
				Workspaces:  info.workspaces,
				Services:    info.services,
			}
		}(i, p)
	}

	wg.Wait()

	// Detect conflicts
	var conflicts []Conflict
	for _, s := range statuses {
		if len(s.Workspaces) > 1 {
			conflicts = append(conflicts, Conflict{
				Port:       s.Port,
				Workspaces: s.Workspaces,
				Services:   s.Services,
			})
		}
	}

	return statuses, conflicts
}

// IsProcessAlive checks whether a process is actively running (and not a defunct zombie).
func IsProcessAlive(pid int) bool {
	if pid <= 1 {
		return false
	}
	if err := syscall.Kill(pid, 0); err != nil {
		return false
	}
	// On Unix, kill(pid, 0) returns 0 even for zombie processes (state Z).
	// Verify state via ps.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ps", "-p", strconv.Itoa(pid), "-o", "stat=")
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	stat := strings.TrimSpace(string(out))
	return stat != "" && !strings.HasPrefix(stat, "Z")
}

// KillProcessList terminates a list of PIDs cleanly:
// 1. Sends SIGTERM first to allow graceful cleanup.
// 2. Polls up to 1.5s for processes to exit.
// 3. Sends SIGKILL to any remaining stubborn processes.
// Guards against terminating self, parent shell/terminal, init, or system processes.
func KillProcessList(pids []int) int {
	if len(pids) == 0 {
		return 0
	}

	myPID := os.Getpid()
	myPPID := os.Getppid()
	var targets []int
	seen := make(map[int]bool)

	for _, pid := range pids {
		if pid <= 1 || pid == myPID || pid == myPPID || seen[pid] {
			continue
		}
		procName := GetProcessName(pid)
		if IsShellOrSystem(procName) {
			continue
		}
		seen[pid] = true
		targets = append(targets, pid)
	}

	if len(targets) == 0 {
		return 0
	}

	// 1. Send SIGTERM first to allow graceful shutdown
	for _, pid := range targets {
		_ = syscall.Kill(pid, syscall.SIGTERM)
	}

	// 2. Wait up to 1.5s for processes to exit
	deadline := time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
		alive := false
		for _, pid := range targets {
			if IsProcessAlive(pid) {
				alive = true
				break
			}
		}
		if !alive {
			return len(targets)
		}
	}

	// 3. Send SIGKILL to any stubborn survivors
	for _, pid := range targets {
		if IsProcessAlive(pid) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}

	return len(targets)
}

// StopPort terminates the process(es) listening on the specified port along with
// their entire runner/supervisor process tree (e.g. air, npm, node, uvicorn, python).
func StopPort(port int) error {
	pids := GetProcessFamily(port)
	if len(pids) == 0 {
		pids = GetPortPIDs(port)
	}
	if len(pids) == 0 {
		return nil
	}

	KillProcessList(pids)

	// Final safeguard: if port is still occupied, force kill direct listeners
	remaining := GetPortPIDs(port)
	if len(remaining) > 0 {
		KillProcessList(remaining)
	}

	return nil
}

// StopWorkspace terminates all processes listening on any ports defined in the workspace,
// as well as any supervisor processes (e.g. air) running in the service directories.
func StopWorkspace(ws *config.Workspace) (int, error) {
	stoppedPIDs := make(map[int]bool)
	seenPorts := make(map[int]bool)

	for _, svc := range ws.Services {
		// 1. Stop all processes belonging to the configured port
		if svc.Port > 0 && !seenPorts[svc.Port] {
			seenPorts[svc.Port] = true
			family := GetProcessFamily(svc.Port)
			if len(family) > 0 {
				_ = StopPort(svc.Port)
				for _, p := range family {
					stoppedPIDs[p] = true
				}
			}
		}

		// 2. Look for orphan supervisors (e.g. air) running in the service directory
		// even if the port is not currently bound (e.g. Go compilation error or crashed child)
		serviceDir := svc.Directory
		if !filepath.IsAbs(serviceDir) && ws.Directory != "" {
			serviceDir = filepath.Join(ws.Directory, serviceDir)
		}

		// Check common dev runners if command contains them
		runners := []string{"air", "node", "bun", "python", "python3"}
		for _, runner := range runners {
			if strings.Contains(svc.Command, runner) {
				orphans := FindProcessByCommandAndCwd(runner, serviceDir)
				for _, opid := range orphans {
					if !stoppedPIDs[opid] {
						// Collect this orphan supervisor and its descendants
						family := append([]int{opid}, GetDescendants(opid)...)
						KillProcessList(family)
						for _, p := range family {
							stoppedPIDs[p] = true
						}
					}
				}
			}
		}
	}

	return len(stoppedPIDs), nil
}
