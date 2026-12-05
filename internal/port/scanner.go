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

// PortDeclaration records that a workspace service claims a specific port.
type PortDeclaration struct {
	Workspace string
	Service   string
}

// PortStatus contains the runtime status of a specific TCP port.
type PortStatus struct {
	Port           int
	Listening      bool
	PID            int
	ProcessName    string
	IsSelf         bool     // True if the listening process belongs to a declaring workspace
	OwnerWorkspace string   // Workspace that owns the listening process, when known
	Duplicate      bool     // Port is declared more than once by services in the same workspace
	Restricted     bool     // True if port is listed in settings.yaml restricted_ports
	RestrictedBy   string   // Label/name for the restricted port entry
	Collisions     []string // Other workspaces that configure this same port
	Declarations   []PortDeclaration
	Workspaces     []string
	Services       []string
}

// Conflict represents a port configured across multiple workspaces.
type Conflict struct {
	Port       int
	Workspaces []string
	Services   []string
}

// processInfo is a single entry from the system process table.
type processInfo struct {
	PID  int
	PPID int
	Comm string
	Args string
}

// Snapshot is a coherent, point-in-time view of TCP listeners and the process
// table. Building it once per command avoids PID races between detection and
// ownership checks, and replaces dozens of per-port lsof/ps/pgrep calls with a
// handful of batched ones.
type Snapshot struct {
	listeners map[int][]int
	procs     map[int]processInfo
	children  map[int][]int
	cwds      map[int]string
	cwdOnce   sync.Once
}

// NewSnapshot captures all listening TCP sockets and the current process table.
func NewSnapshot() *Snapshot {
	s := &Snapshot{
		listeners: make(map[int][]int),
		procs:     make(map[int]processInfo),
		children:  make(map[int][]int),
		cwds:      make(map[int]string),
	}
	s.loadListeners()
	s.loadProcesses()
	return s
}

// CheckPort probes whether a TCP port is currently listening, and if so,
// resolves its PID and process name.
func CheckPort(port int) (listening bool, pid int, processName string) {
	if port <= 0 || port > 65535 {
		return false, 0, ""
	}
	return NewSnapshot().Check(port)
}

func dialLoopback(port int) bool {
	targets := []string{
		fmt.Sprintf("127.0.0.1:%d", port),
		fmt.Sprintf("[::1]:%d", port),
	}
	for _, target := range targets {
		conn, err := net.DialTimeout("tcp", target, 30*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return true
		}
	}
	return false
}

// loadListeners parses one batch lsof call. Unlike a loopback dial, this sees
// listeners bound to a specific LAN/VPN address as well.
func (s *Snapshot) loadListeners() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "lsof", "-nP", "-iTCP", "-sTCP:LISTEN", "-F", "pn")
	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		return
	}

	curPID := 0
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		switch {
		case strings.HasPrefix(line, "p"):
			curPID, _ = strconv.Atoi(line[1:])
		case strings.HasPrefix(line, "n") && curPID > 1:
			p := parseLsofPort(line[1:])
			if p > 0 && !containsInt(s.listeners[p], curPID) {
				s.listeners[p] = append(s.listeners[p], curPID)
			}
		}
	}
}

func parseLsofPort(name string) int {
	idx := strings.LastIndex(name, ":")
	if idx < 0 || idx == len(name)-1 {
		return 0
	}
	p, err := strconv.Atoi(name[idx+1:])
	if err != nil || p <= 0 || p > 65535 {
		return 0
	}
	return p
}

// loadProcesses builds the process tree from two ps calls: one for parentage and
// executable paths, one for full command lines (used for ownership matching).
func (s *Snapshot) loadProcesses() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	out, err := exec.CommandContext(ctx, "ps", "-axo", "pid=,ppid=,comm=").Output()
	if err != nil && len(out) == 0 {
		return
	}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		pid, err1 := strconv.Atoi(fields[0])
		ppid, err2 := strconv.Atoi(fields[1])
		if err1 != nil || err2 != nil {
			continue
		}
		s.procs[pid] = processInfo{
			PID:  pid,
			PPID: ppid,
			Comm: strings.Join(fields[2:], " "),
		}
	}

	out, err = exec.CommandContext(ctx, "ps", "-axo", "pid=,args=").Output()
	if err != nil && len(out) == 0 {
		s.buildChildren()
		return
	}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil {
			continue
		}
		pi, ok := s.procs[pid]
		if !ok {
			continue
		}
		pi.Args = strings.Join(fields[1:], " ")
		s.procs[pid] = pi
	}

	s.buildChildren()
}

func (s *Snapshot) buildChildren() {
	for pid, pi := range s.procs {
		if pi.PPID > 1 && pid > 1 {
			s.children[pi.PPID] = append(s.children[pi.PPID], pid)
		}
	}
}

// loadCwds fetches working directories for every process that belongs to a
// listening port family. It runs at most once per snapshot, on first use.
func (s *Snapshot) loadCwds() {
	var initial []int
	for port := range s.listeners {
		initial = append(initial, s.Family(port)...)
	}
	s.ensureCwds(initial)
}

// ensureCwds batch-fetches working directories for any PIDs in list not yet cached.
func (s *Snapshot) ensureCwds(pids []int) {
	seen := make(map[int]bool)
	var missing []int
	for _, pid := range pids {
		if pid <= 1 || seen[pid] {
			continue
		}
		seen[pid] = true
		if _, ok := s.cwds[pid]; !ok {
			missing = append(missing, pid)
		}
	}
	if len(missing) == 0 {
		return
	}
	sort.Ints(missing)

	// lsof accepts a comma-separated PID list; keep batches bounded.
	for start := 0; start < len(missing); start += 100 {
		end := start + 100
		if end > len(missing) {
			end = len(missing)
		}
		batch := missing[start:end]
		pidList := make([]string, 0, len(batch))
		for _, pid := range batch {
			pidList = append(pidList, strconv.Itoa(pid))
		}

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		cmd := exec.CommandContext(ctx, "lsof", "-a", "-d", "cwd", "-p", strings.Join(pidList, ","), "-F", "pn")
		out, err := cmd.Output()
		cancel()
		if err != nil && len(out) == 0 {
			continue
		}

		curPID := 0
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			switch {
			case strings.HasPrefix(line, "p"):
				curPID, _ = strconv.Atoi(line[1:])
			case strings.HasPrefix(line, "n") && curPID > 1:
				s.cwds[curPID] = filepath.Clean(line[1:])
			}
		}
	}
}

func (s *Snapshot) cwd(pid int) string {
	s.cwdOnce.Do(s.loadCwds)
	return s.cwds[pid]
}

// Check reports whether a port is listening, plus its first listener PID and
// process name. The lsof snapshot catches non-loopback binds; the loopback dial
// remains the fallback for sockets owned by another user.
func (s *Snapshot) Check(port int) (bool, int, string) {
	if port <= 0 || port > 65535 {
		return false, 0, ""
	}
	pids := s.listeners[port]
	listening := len(pids) > 0
	if !listening {
		listening = dialLoopback(port)
	}
	pid := 0
	if len(pids) > 0 {
		pid = pids[0]
	}
	return listening, pid, s.ProcessName(pid)
}

// ProcessName returns the base command name for a PID, if known.
func (s *Snapshot) ProcessName(pid int) string {
	if pid <= 1 {
		return ""
	}
	if pi, ok := s.procs[pid]; ok && pi.Comm != "" {
		return filepath.Base(pi.Comm)
	}
	return GetProcessName(pid)
}

// ListenerPIDs returns fresh copies of the PIDs listening on a port.
func (s *Snapshot) ListenerPIDs(port int) []int {
	return append([]int(nil), s.listeners[port]...)
}

// Family returns all PIDs associated with a listening port: direct listeners,
// their supervisor ancestors, and child workers (including siblings sharing a
// supervisor). Everything is resolved from the in-memory process table.
func (s *Snapshot) Family(port int) []int {
	direct := s.listeners[port]
	if len(direct) == 0 {
		return nil
	}

	myPID := os.Getpid()
	myPPID := os.Getppid()
	seen := map[int]bool{0: true, 1: true, myPID: true, myPPID: true}
	var all []int

	add := func(pid int) bool {
		if pid <= 1 || seen[pid] {
			return false
		}
		seen[pid] = true
		all = append(all, pid)
		return true
	}

	for _, pid := range direct {
		add(pid)

		// Trace upwards through non-shell supervisors (air, npm, node, ...).
		curr := pid
		for {
			pi, ok := s.procs[curr]
			if !ok {
				break
			}
			ppid := pi.PPID
			if ppid <= 1 || seen[ppid] {
				break
			}
			parent, ok := s.procs[ppid]
			if !ok || IsShellOrSystem(parent.Comm) {
				break
			}
			add(ppid)
			curr = ppid
		}
	}

	// Add every descendant of the current family, so a supervisor's other
	// workers are included even when they do not hold the port themselves.
	return s.expandDescendants(all, seen)
}

func (s *Snapshot) expandDescendants(roots []int, seen map[int]bool) []int {
	if seen == nil {
		myPID := os.Getpid()
		myPPID := os.Getppid()
		seen = map[int]bool{0: true, 1: true, myPID: true, myPPID: true}
		for _, r := range roots {
			seen[r] = true
		}
	}
	all := append([]int(nil), roots...)
	queue := append([]int(nil), roots...)
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		for _, child := range s.children[pid] {
			if child <= 1 || seen[child] {
				continue
			}
			seen[child] = true
			all = append(all, child)
			queue = append(queue, child)
		}
	}
	return all
}

// serviceCommandSpec extracts the executable name and distinctive argument tokens
// from a service's shell command (stripping leading ENV=val assignments).
func serviceCommandSpec(command string) (bin string, tokens []string) {
	fields := strings.Fields(command)
	idx := 0
	for idx < len(fields) && isEnvAssignment(fields[idx]) {
		idx++
	}
	if idx >= len(fields) {
		return "", nil
	}

	// Unwrap "go tool <bin>" so we match the actual tool binary (e.g. air).
	if filepath.Base(fields[idx]) == "go" && idx+2 < len(fields) && fields[idx+1] == "tool" {
		idx += 2
	}

	bin = strings.ToLower(filepath.Base(fields[idx]))
	for _, tok := range fields[idx+1:] {
		if tok == "--" || tok == "&&" || tok == "||" || tok == ";" || tok == "|" {
			if tok != "--" {
				break
			}
			continue
		}
		clean := strings.Trim(tok, `"'`)
		if clean == "" {
			continue
		}
		tokens = append(tokens, clean)
	}
	return bin, tokens
}

func isEnvAssignment(tok string) bool {
	eq := strings.IndexByte(tok, '=')
	if eq <= 0 {
		return false
	}
	for i := 0; i < eq; i++ {
		c := tok[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_') {
			return false
		}
		if i == 0 && c >= '0' && c <= '9' {
			return false
		}
	}
	return true
}

func matchesCommandBin(comm, bin string) bool {
	if bin == "" || comm == "" {
		return false
	}
	base := strings.ToLower(filepath.Base(comm))
	if base == bin {
		return true
	}
	if strings.HasPrefix(bin, "python") && strings.HasPrefix(base, "python") {
		return true
	}
	return false
}

func matchesServiceArgs(args, bin string, tokens []string) bool {
	if args == "" {
		return false
	}
	// If the command has no extra args (e.g. "air"), binary match is sufficient.
	if len(tokens) == 0 {
		return true
	}

	argsLower := strings.ToLower(args)
	argFields := strings.Fields(argsLower)

	// Require non-flag positional subcommand tokens (e.g. "artisan", "queue:work", "uvicorn", "main:app")
	// and any explicit port numbers to appear in the process args.
	for _, tok := range tokens {
		tLower := strings.ToLower(tok)
		if strings.HasPrefix(tLower, "-") {
			continue
		}
		// Skip generic runner verbs that wrappers sometimes elide, unless it's the only token.
		if (tLower == "run" || tLower == "-m") && len(tokens) > 1 {
			continue
		}
		matched := false
		for _, af := range argFields {
			if af == tLower || strings.HasSuffix(af, "/"+tLower) || strings.Contains(af, "="+tLower) {
				matched = true
				break
			}
		}
		if !matched && !strings.Contains(argsLower, tLower) {
			return false
		}
	}
	return true
}

// FindServicePIDs finds processes belonging to svc (matching command binary,
// command-line tokens, and working directory) plus their descendants. Useful
// both for portless workers (e.g. queue:work) and crashed/rebuilding supervisors.
func (s *Snapshot) FindServicePIDs(svc config.Service, wsDir string) []int {
	serviceDir := svc.Directory
	if serviceDir == "" {
		serviceDir = wsDir
	} else if !filepath.IsAbs(serviceDir) && wsDir != "" {
		serviceDir = filepath.Join(wsDir, serviceDir)
	}
	if serviceDir == "" || isBroadDir(serviceDir) {
		return nil
	}
	resolvedDir := cleanPath(serviceDir)

	bin, tokens := serviceCommandSpec(svc.Command)
	if bin == "" {
		return nil
	}

	myPID := os.Getpid()
	myPPID := os.Getppid()
	var candidates []int

	for pid, pi := range s.procs {
		if pid <= 1 || pid == myPID || pid == myPPID {
			continue
		}
		if IsShellOrSystem(pi.Comm) {
			continue
		}
		if !matchesCommandBin(pi.Comm, bin) {
			continue
		}
		if !matchesServiceArgs(pi.Args, bin, tokens) {
			continue
		}
		candidates = append(candidates, pid)
	}

	if len(candidates) == 0 {
		return nil
	}

	s.cwdOnce.Do(s.loadCwds)
	s.ensureCwds(candidates)

	var matchedRoots []int
	for _, pid := range candidates {
		cwd := s.cwds[pid]
		if cwd != "" && cleanPath(cwd) == resolvedDir {
			matchedRoots = append(matchedRoots, pid)
		}
	}

	if len(matchedRoots) == 0 {
		return nil
	}
	sort.Ints(matchedRoots)
	return s.expandDescendants(matchedRoots, nil)
}

// processTargets returns the paths a process could have been started from:
// its working directory, its executable directory, and absolute paths found in
// its command line (e.g. "node /project/app.js" started from "/").
func (s *Snapshot) processTargets(pid int) []string {
	pi := s.procs[pid]
	var targets []string
	if cwd := s.cwd(pid); cwd != "" {
		targets = append(targets, cwd)
	}
	if pi.Comm != "" {
		targets = append(targets, filepath.Dir(pi.Comm))
	}
	targets = append(targets, pathTokens(pi.Args)...)
	return targets
}

// MatchDepth returns the length of the most specific configured directory that
// contains any process in the port's family, or 0 when the port is not owned.
func (s *Snapshot) MatchDepth(port int, dirs ...string) int {
	return s.matchDepthPIDs(s.Family(port), dirs...)
}

func (s *Snapshot) matchDepthPIDs(pids []int, dirs ...string) int {
	best := 0
	for _, pid := range pids {
		for _, target := range s.processTargets(pid) {
			for _, dir := range dirs {
				if dir == "" || !isDirOrSubdir(target, dir) {
					continue
				}
				depth := len(filepath.Clean(dir))
				if depth > best {
					best = depth
				}
			}
		}
	}
	return best
}

// IsOwnedBy reports whether a port's process family runs inside any of dirs.
func (s *Snapshot) IsOwnedBy(port int, dirs ...string) bool {
	return s.MatchDepth(port, dirs...) > 0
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
	if isBroadDir(cleanTarget) {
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

// GetProcessArgs retrieves the full command line of a PID via ps.
func GetProcessArgs(pid int) string {
	if pid <= 1 {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ps", "-p", strconv.Itoa(pid), "-o", "args=")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// isBroadDir reports directories too generic to establish project ownership.
func isBroadDir(dir string) bool {
	if dir == "" {
		return true
	}
	cleaned := filepath.Clean(dir)
	resolved := cleanPath(cleaned)
	broad := []string{
		"/", "/Users", "/home", "/tmp", "/var", "/private",
		"/private/tmp", "/private/var", "/private/var/tmp",
	}
	for _, b := range broad {
		if cleaned == b || resolved == b {
			return true
		}
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		cleanHome := filepath.Clean(home)
		if cleaned == cleanHome || resolved == cleanHome || cleaned == cleanPath(cleanHome) {
			return true
		}
	}
	return false
}

func cleanPath(path string) string {
	path = filepath.Clean(path)
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return filepath.Clean(resolved)
	}
	return path
}

// isDirOrSubdir returns true if target is equal to parent or a subdirectory inside parent.
func isDirOrSubdir(target, parent string) bool {
	if target == "" || parent == "" {
		return false
	}
	target = cleanPath(target)
	parent = cleanPath(parent)
	if isBroadDir(parent) {
		return false
	}
	if target == parent {
		return true
	}
	rel, err := filepath.Rel(parent, target)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// pathTokens extracts absolute paths from a command line, including flag values
// like "--config=/project/air.toml" and file:// URLs.
func pathTokens(args string) []string {
	var tokens []string
	for _, tok := range strings.Fields(args) {
		tok = strings.Trim(tok, `"'`)
		if idx := strings.LastIndex(tok, "="); idx >= 0 && idx < len(tok)-1 {
			tok = tok[idx+1:]
		}
		tok = strings.TrimPrefix(tok, "file://")
		if strings.HasPrefix(tok, "~/") {
			if home, err := os.UserHomeDir(); err == nil {
				tok = filepath.Join(home, tok[2:])
			}
		}
		if !filepath.IsAbs(tok) {
			continue
		}
		tokens = append(tokens, tok)
	}
	return tokens
}

// IsProcessInDirectory checks if a process (its working directory, executable,
// or command-line paths) is located within the target directory.
func IsProcessInDirectory(pid int, dir string) bool {
	if pid <= 1 || dir == "" {
		return false
	}

	if cwd := GetProcessCwd(pid); cwd != "" && isDirOrSubdir(cwd, dir) {
		return true
	}
	if comm := GetProcessCommPath(pid); comm != "" && isDirOrSubdir(filepath.Dir(comm), dir) {
		return true
	}
	for _, tok := range pathTokens(GetProcessArgs(pid)) {
		if isDirOrSubdir(tok, dir) {
			return true
		}
	}
	return false
}

// IsPortOwnedByService checks if any process in the port's process family
// is running inside the service directory or workspace directory.
func IsPortOwnedByService(port int, svcDir string, wsDir string) bool {
	return NewSnapshot().IsOwnedBy(port, svcDir, wsDir)
}

// GetProcessFamily returns all PIDs associated with a listening port.
func GetProcessFamily(port int) []int {
	return NewSnapshot().Family(port)
}

func containsInt(items []int, needle int) bool {
	for _, item := range items {
		if item == needle {
			return true
		}
	}
	return false
}

func containsString(items []string, needle string) bool {
	for _, item := range items {
		if item == needle {
			return true
		}
	}
	return false
}

// ScanWorkspace scans all ports associated with a single workspace.
// If allWorkspaces is provided, it detects cross-workspace port collisions and
// intra-workspace duplicate declarations. For listening ports, it verifies
// whether the process belongs to this workspace (IsSelf).
func ScanWorkspace(ws *config.Workspace, allWorkspaces ...*config.Workspace) []PortStatus {
	return ScanWorkspaceWithRestricted(ws, nil, allWorkspaces...)
}

// ScanWorkspaceWithRestricted behaves like ScanWorkspace while also checking
// each service port against explicitly configured restricted ports.
func ScanWorkspaceWithRestricted(ws *config.Workspace, restricted map[int]string, allWorkspaces ...*config.Workspace) []PortStatus {
	collisions := make(map[int][]string)
	for _, other := range allWorkspaces {
		if other.Key == ws.Key {
			continue
		}
		for _, svc := range other.Services {
			if svc.Port > 0 && !containsString(collisions[svc.Port], other.Key) {
				collisions[svc.Port] = append(collisions[svc.Port], other.Key)
			}
		}
	}

	ownCount := make(map[int]int)
	for _, svc := range ws.Services {
		if svc.Port > 0 {
			ownCount[svc.Port]++
		}
	}

	snap := NewSnapshot()
	var statuses []PortStatus
	for _, svc := range ws.Services {
		if svc.Port <= 0 {
			pids := snap.FindServicePIDs(svc, ws.Directory)
			listening := len(pids) > 0
			pid := 0
			proc := ""
			if listening {
				pid = pids[0]
				proc = snap.ProcessName(pid)
			}
			statuses = append(statuses, PortStatus{
				Port:        0,
				Listening:   listening,
				PID:         pid,
				ProcessName: proc,
				IsSelf:      listening,
				Workspaces:  []string{ws.Key},
				Services:    []string{svc.Name},
			})
			continue
		}
		listening, pid, proc := snap.Check(svc.Port)
		isSelf := false
		if listening {
			isSelf = snap.IsOwnedBy(svc.Port, svc.Directory, ws.Directory)
		}

		restrictedBy, isRestricted := restricted[svc.Port]
		otherWs := append([]string(nil), collisions[svc.Port]...)
		statuses = append(statuses, PortStatus{
			Port:         svc.Port,
			Listening:    listening,
			PID:          pid,
			ProcessName:  proc,
			IsSelf:       isSelf,
			Duplicate:    ownCount[svc.Port] > 1,
			Restricted:   isRestricted,
			RestrictedBy: restrictedBy,
			Collisions:   otherWs,
			Workspaces:   append([]string{ws.Key}, otherWs...),
			Services:     []string{svc.Name},
		})
	}
	return statuses
}

type portDecl struct {
	workspace *config.Workspace
	service   config.Service
}

type portInfo struct {
	port         int
	workspaces   []string
	services     []string
	decls        []portDecl
	duplicate    bool
	restricted   bool
	restrictedBy string
}

// ScanAll builds a global port map across all workspaces, probes their listening status,
// attributes listeners to workspaces, and identifies conflicts (ports configured
// across multiple workspaces) and duplicate declarations.
func ScanAll(workspaces []*config.Workspace) ([]PortStatus, []Conflict) {
	return ScanAllWithRestricted(workspaces, nil)
}

// ScanAllWithRestricted behaves like ScanAll while also incorporating explicit
// restricted ports from global settings.
func ScanAllWithRestricted(workspaces []*config.Workspace, restricted map[int]string) ([]PortStatus, []Conflict) {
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
			if !containsString(info.workspaces, ws.Key) {
				info.workspaces = append(info.workspaces, ws.Key)
			}
			for _, existing := range info.decls {
				if existing.workspace.Key == ws.Key {
					info.duplicate = true
					break
				}
			}
			info.decls = append(info.decls, portDecl{workspace: ws, service: svc})
			info.services = append(info.services, svc.Name)
		}
	}

	for p, label := range restricted {
		if p <= 0 || p > 65535 {
			continue
		}
		info, exists := portMap[p]
		if !exists {
			info = &portInfo{port: p}
			portMap[p] = info
			ports = append(ports, p)
		}
		info.restricted = true
		info.restrictedBy = label
	}

	sort.Ints(ports)
	snap := NewSnapshot()

	// Probe ports concurrently with bounded concurrency to prevent socket/FD exhaustion.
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
			listening, pid, proc := snap.Check(port)

			owner := ""
			isSelf := false
			if listening && len(info.decls) > 0 {
				family := snap.Family(port)
				best := 0
				for _, decl := range info.decls {
					depth := snap.matchDepthPIDs(family, decl.service.Directory, decl.workspace.Directory)
					if depth > best {
						best = depth
						owner = decl.workspace.Key
					}
				}
				isSelf = best > 0
			}

			declarations := make([]PortDeclaration, 0, len(info.decls))
			for _, decl := range info.decls {
				declarations = append(declarations, PortDeclaration{
					Workspace: decl.workspace.Key,
					Service:   decl.service.Name,
				})
			}

			statuses[idx] = PortStatus{
				Port:           port,
				Listening:      listening,
				PID:            pid,
				ProcessName:    proc,
				IsSelf:         isSelf,
				OwnerWorkspace: owner,
				Duplicate:      info.duplicate,
				Restricted:     info.restricted,
				RestrictedBy:   info.restrictedBy,
				Declarations:   declarations,
				Workspaces:     info.workspaces,
				Services:       info.services,
			}
		}(i, p)
	}

	wg.Wait()

	// Detect conflicts (multi-workspace collisions or workspace colliding with a restricted port)
	var conflicts []Conflict
	for _, s := range statuses {
		if len(s.Workspaces) > 1 || (s.Restricted && len(s.Workspaces) > 0) {
			wsList := append([]string(nil), s.Workspaces...)
			svcList := append([]string(nil), s.Services...)
			if s.Restricted {
				label := s.RestrictedBy
				if label == "" {
					label = "restricted"
				}
				wsList = append(wsList, "restricted")
				svcList = append(svcList, label)
			}
			conflicts = append(conflicts, Conflict{
				Port:       s.Port,
				Workspaces: wsList,
				Services:   svcList,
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

// StopResult summarizes the outcome of stopping a workspace.
type StopResult struct {
	Stopped int
	Skipped []PortStatus
}

// StopWorkspace terminates all processes listening on ports defined in the workspace,
// as well as orphan supervisor processes (e.g. air) running in the service directories.
// Foreign processes are skipped unless force is true, so `turn off` cannot kill another
// project that happens to hold one of this workspace's declared ports.
func StopWorkspace(ws *config.Workspace, force bool) (StopResult, error) {
	snap := NewSnapshot()
	seenPorts := make(map[int]bool)
	attempted := make(map[int]bool)
	stoppedPIDs := make(map[int]bool)
	var targets []int
	var skipped []PortStatus

	addTarget := func(pid int) {
		if pid > 1 && !stoppedPIDs[pid] {
			stoppedPIDs[pid] = true
			targets = append(targets, pid)
		}
	}

	for _, svc := range ws.Services {
		// 1. Stop all processes belonging to the configured port, if we own them.
		if svc.Port > 0 && !seenPorts[svc.Port] {
			seenPorts[svc.Port] = true
			listening, pid, proc := snap.Check(svc.Port)
			if listening {
				owned := snap.IsOwnedBy(svc.Port, svc.Directory, ws.Directory)
				if !owned && !force {
					skipped = append(skipped, PortStatus{
						Port:        svc.Port,
						Listening:   true,
						PID:         pid,
						ProcessName: proc,
						Services:    []string{svc.Name},
					})
				} else {
					attempted[svc.Port] = true
					family := snap.Family(svc.Port)
					if len(family) == 0 {
						family = snap.ListenerPIDs(svc.Port)
					}
					for _, p := range family {
						addTarget(p)
					}
				}
			}
		}

		// 2. Look for matching service processes (portless workers like queue:work,
		// or supervisors like air whose child has crashed and released the port).
		for _, pid := range snap.FindServicePIDs(svc, ws.Directory) {
			addTarget(pid)
		}
	}

	KillProcessList(targets)

	// Final safeguard for ports we attempted to stop: if a listener survived or
	// rebound, only kill it when it is still ours (or force was requested).
	var verify *Snapshot
	for port := range attempted {
		remaining := GetPortPIDs(port)
		if len(remaining) == 0 {
			continue
		}
		if !force {
			if verify == nil {
				verify = NewSnapshot()
			}
			owned := false
			for _, svc := range ws.Services {
				if svc.Port == port && verify.IsOwnedBy(port, svc.Directory, ws.Directory) {
					owned = true
					break
				}
			}
			if !owned {
				continue
			}
		}
		KillProcessList(remaining)
	}

	return StopResult{Stopped: len(stoppedPIDs), Skipped: skipped}, nil
}
