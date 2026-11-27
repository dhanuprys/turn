package port

import (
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

// GetPortPIDs returns all PIDs currently listening on a TCP port.
func GetPortPIDs(port int) []int {
	cmd := exec.Command("lsof", "-nP", fmt.Sprintf("-tiTCP:%d", port), "-sTCP:LISTEN")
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
	cmd := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "comm=")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	raw := strings.TrimSpace(string(out))
	return filepath.Base(raw)
}

// ScanWorkspace scans all ports associated with a single workspace.
func ScanWorkspace(ws *config.Workspace) []PortStatus {
	var statuses []PortStatus
	for _, svc := range ws.Services {
		if svc.Port <= 0 {
			continue
		}
		listening, pid, proc := CheckPort(svc.Port)
		statuses = append(statuses, PortStatus{
			Port:        svc.Port,
			Listening:   listening,
			PID:         pid,
			ProcessName: proc,
			Workspaces:  []string{ws.Key},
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

	// Probe ports concurrently
	statuses := make([]PortStatus, len(ports))
	var wg sync.WaitGroup

	for i, p := range ports {
		wg.Add(1)
		go func(idx int, port int) {
			defer wg.Done()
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

// StopPort terminates the process(es) listening on the specified port.
// Sends SIGTERM first, polls for up to 1.5s, then sends SIGKILL if still alive.
func StopPort(port int) error {
	pids := GetPortPIDs(port)
	if len(pids) == 0 {
		return nil
	}

	myPID := os.Getpid()

	for _, pid := range pids {
		if pid <= 1 || pid == myPID {
			continue
		}

		// 1. Send SIGTERM
		_ = syscall.Kill(pid, syscall.SIGTERM)
	}

	// Wait up to 1.5s for graceful termination
	deadline := time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
		alive := false
		for _, pid := range pids {
			if pid <= 1 || pid == myPID {
				continue
			}
			if err := syscall.Kill(pid, 0); err == nil {
				alive = true
				break
			}
		}
		if !alive {
			return nil
		}
	}

	// 2. Force kill remaining processes with SIGKILL
	for _, pid := range pids {
		if pid <= 1 || pid == myPID {
			continue
		}
		if err := syscall.Kill(pid, 0); err == nil {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}

	return nil
}

// StopWorkspace terminates all processes listening on any ports defined in the workspace.
func StopWorkspace(ws *config.Workspace) (int, error) {
	stoppedCount := 0
	seenPorts := make(map[int]bool)

	for _, svc := range ws.Services {
		if svc.Port <= 0 || seenPorts[svc.Port] {
			continue
		}
		seenPorts[svc.Port] = true

		pids := GetPortPIDs(svc.Port)
		if len(pids) > 0 {
			if err := StopPort(svc.Port); err != nil {
				return stoppedCount, err
			}
			stoppedCount += len(pids)
		}
	}

	return stoppedCount, nil
}
