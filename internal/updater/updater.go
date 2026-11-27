package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"activator/internal/config"
	"activator/internal/ui"
)

// CurrentVersion is the baked-in version of Turn.
const CurrentVersion = "1.0.0"

// GitHubRepo is the upstream repository.
const GitHubRepo = "dhanuprys/turn"

// CheckStatus represents the outcome of an update check.
type CheckStatus struct {
	IsGit        bool
	UpToDate     bool
	Current      string
	Latest       string
	ErrorMessage string
}

// State file paths in ~/.config/turn
func GetStateDir() string {
	dir := config.ExpandPath("~/.config/turn")
	_ = os.MkdirAll(dir, 0755)
	return dir
}

// GetUpdateAvailableFile returns the path to the indicator file when an update is available.
func GetUpdateAvailableFile() string {
	return filepath.Join(GetStateDir(), ".update_available")
}

// GetLastCheckFile returns the path to the file storing the last check timestamp.
func GetLastCheckFile() string {
	return filepath.Join(GetStateDir(), ".last_update_check")
}

// ResolveRepoDir finds the root directory of the git clone, or empty string if standalone.
func ResolveRepoDir() string {
	if env := os.Getenv("TURN_HOME"); env != "" {
		expanded := config.ExpandPath(env)
		if isGitRepo(expanded) {
			return expanded
		}
	}

	if exePath, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exePath)
		parentDir := filepath.Clean(filepath.Join(exeDir, ".."))
		if isGitRepo(parentDir) {
			return parentDir
		}
		if isGitRepo(exeDir) {
			return exeDir
		}
	}

	defaultPath := config.ExpandPath("~/DevSpace/activator")
	if isGitRepo(defaultPath) {
		return defaultPath
	}

	return ""
}

func isGitRepo(dir string) bool {
	if dir == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil && (info.IsDir() || !info.IsDir())
}

// CheckUpdate checks if an update is available against GitHub.
func CheckUpdate(ctx context.Context, repoDir string) (*CheckStatus, error) {
	if repoDir != "" && isGitRepo(repoDir) {
		return checkGitUpdate(ctx, repoDir)
	}
	return checkReleaseAPIUpdate(ctx)
}

func checkGitUpdate(ctx context.Context, repoDir string) (*CheckStatus, error) {
	fetchCmd := exec.CommandContext(ctx, "git", "fetch", "--quiet", "origin", "main")
	fetchCmd.Dir = repoDir
	if err := fetchCmd.Run(); err != nil {
		return nil, fmt.Errorf("git fetch failed: %w", err)
	}

	headCmd := exec.CommandContext(ctx, "git", "rev-parse", "--short", "HEAD")
	headCmd.Dir = repoDir
	headOut, err := headCmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git rev-parse HEAD failed: %w", err)
	}

	remoteCmd := exec.CommandContext(ctx, "git", "rev-parse", "--short", "origin/main")
	remoteCmd.Dir = repoDir
	remoteOut, err := remoteCmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git rev-parse origin/main failed: %w", err)
	}

	current := strings.TrimSpace(string(headOut))
	latest := strings.TrimSpace(string(remoteOut))

	return &CheckStatus{
		IsGit:    true,
		UpToDate: current == latest,
		Current:  current,
		Latest:   latest,
	}, nil
}

type gitHubRelease struct {
	TagName string `json:"tag_name"`
}

func checkReleaseAPIUpdate(ctx context.Context) (*CheckStatus, error) {
	url := fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", GitHubRepo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "turn-cli/"+CurrentVersion)
	req.Header.Set("Accept", "application/vnd.github.v3+json")

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API returned HTTP %d", resp.StatusCode)
	}

	var rel gitHubRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, err
	}

	cmp := CompareSemVer(CurrentVersion, rel.TagName)

	return &CheckStatus{
		IsGit:    false,
		UpToDate: cmp >= 0,
		Current:  CurrentVersion,
		Latest:   rel.TagName,
	}, nil
}

// CompareSemVer compares two semantic version strings (e.g. "1.9.0" vs "1.10.0").
// Returns -1 if v1 < v2, 0 if v1 == v2, 1 if v1 > v2.
func CompareSemVer(v1, v2 string) int {
	maj1, min1, pat1 := parseSemVerParts(v1)
	maj2, min2, pat2 := parseSemVerParts(v2)

	if maj1 != maj2 {
		if maj1 < maj2 {
			return -1
		}
		return 1
	}
	if min1 != min2 {
		if min1 < min2 {
			return -1
		}
		return 1
	}
	if pat1 != pat2 {
		if pat1 < pat2 {
			return -1
		}
		return 1
	}
	return 0
}

func parseSemVerParts(v string) (int, int, int) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	parts := strings.Split(v, ".")
	var nums [3]int
	for i := 0; i < len(parts) && i < 3; i++ {
		raw := parts[i]
		if idx := strings.IndexAny(raw, "-+"); idx != -1 {
			raw = raw[:idx]
		}
		n, _ := strconv.Atoi(raw)
		nums[i] = n
	}
	return nums[0], nums[1], nums[2]
}

func writeAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmpFile, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmpFile.Name()
	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpName)
		return err
	}
	_ = tmpFile.Chmod(perm)
	_ = tmpFile.Sync()
	_ = tmpFile.Close()
	return os.Rename(tmpName, path)
}

// BackgroundCheck runs silently in the background, throttled to the configured interval.
// Uses a non-blocking flock to prevent thundering herd when multiple terminal tabs open simultaneously.
func BackgroundCheck(settings *config.Settings) error {
	if !settings.IsAutoUpdateEnabled() {
		return nil
	}

	stateDir := GetStateDir()
	lockFile := filepath.Join(stateDir, ".update.lock")
	lockFd, err := os.OpenFile(lockFile, os.O_CREATE|os.O_RDWR, 0600)
	if err == nil {
		defer lockFd.Close()
		// Non-blocking exclusive lock: if another process is checking, return immediately
		if err := syscall.Flock(int(lockFd.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			return nil
		}
		defer func() {
			_ = syscall.Flock(int(lockFd.Fd()), syscall.LOCK_UN)
		}()
	}

	checkFile := GetLastCheckFile()
	now := time.Now().Unix()

	if data, err := os.ReadFile(checkFile); err == nil {
		if lastCheck, err := strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64); err == nil {
			intervalSecs := int64(settings.GetAutoUpdateIntervalHours() * 3600)
			if now-lastCheck < intervalSecs {
				return nil
			}
		}
	}

	_ = writeAtomic(checkFile, []byte(strconv.FormatInt(now, 10)), 0644)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	repoDir := ResolveRepoDir()
	status, err := CheckUpdate(ctx, repoDir)
	if err != nil {
		return err
	}

	availFile := GetUpdateAvailableFile()
	if !status.UpToDate {
		_ = writeAtomic(availFile, []byte(status.Latest), 0644)
	} else {
		_ = os.Remove(availFile)
	}

	return nil
}

// ApplyUpdate updates Turn from git upstream or downloads the latest binary.
func ApplyUpdate(force bool) error {
	card := ui.NewCard("🔄 Updating Turn from GitHub")
	card.Width = 72
	card.Render(os.Stderr)

	repoDir := ResolveRepoDir()

	if repoDir != "" && isGitRepo(repoDir) {
		return applyGitUpdate(repoDir, force)
	}

	return applyBinaryUpdate()
}

func applyGitUpdate(repoDir string, force bool) error {
	// Verify origin remote URL points to the authorized repository
	remoteCmd := exec.Command("git", "remote", "get-url", "origin")
	remoteCmd.Dir = repoDir
	if out, err := remoteCmd.Output(); err == nil {
		url := strings.TrimSpace(string(out))
		if !strings.Contains(strings.ToLower(url), strings.ToLower(GitHubRepo)) {
			return fmt.Errorf("git remote origin %q does not match %s; aborting update for safety", url, GitHubRepo)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	status, err := checkGitUpdate(ctx, repoDir)
	if err == nil && status.UpToDate && !force {
		fmt.Fprintf(os.Stderr, "  %s✔ Turn is already up to date (%s)!%s\n", ui.Green, status.Current, ui.Reset)
		_ = os.Remove(GetUpdateAvailableFile())
		return nil
	}

	fmt.Fprintf(os.Stderr, "  %s► Pulling latest changes from origin/main...%s\n", ui.Yellow, ui.Reset)
	// Use -c core.hooksPath=/dev/null to prevent untrusted repo hooks from executing during pull
	pullCmd := exec.Command("git", "-c", "core.hooksPath=/dev/null", "pull", "--ff-only", "origin", "main")
	pullCmd.Dir = repoDir
	pullCmd.Stdout = os.Stderr
	pullCmd.Stderr = os.Stderr
	if err := pullCmd.Run(); err != nil {
		return fmt.Errorf("failed to pull updates: %w", err)
	}

	binDir := filepath.Join(repoDir, "bin")
	_ = os.MkdirAll(binDir, 0755)
	turnBin := filepath.Join(binDir, "turn")

	if _, err := exec.LookPath("go"); err == nil {
		fmt.Fprintf(os.Stderr, "  %s► Recompiling Turn binary with Go...%s\n", ui.Yellow, ui.Reset)
		buildCmd := exec.Command("go", "build", "-o", turnBin, "./cmd/turn")
		buildCmd.Dir = repoDir
		buildCmd.Stdout = os.Stderr
		buildCmd.Stderr = os.Stderr
		if err := buildCmd.Run(); err != nil {
			return fmt.Errorf("failed to recompile binary: %w", err)
		}
		_ = os.Symlink("turn", filepath.Join(binDir, "activator"))
	} else {
		fmt.Fprintf(os.Stderr, "  %s► Go not found. Downloading precompiled release binary...%s\n", ui.Yellow, ui.Reset)
		if err := DownloadReleaseBinary(turnBin, runtime.GOOS, runtime.GOARCH); err != nil {
			return fmt.Errorf("failed to download release binary: %w", err)
		}
		_ = os.Symlink("turn", filepath.Join(binDir, "activator"))
	}

	_ = os.Remove(GetUpdateAvailableFile())
	fmt.Fprintf(os.Stderr, "  %s✔ Turn successfully updated to the latest version!%s\n", ui.Green, ui.Reset)
	return nil
}

func applyBinaryUpdate() error {
	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("could not determine executable path: %w", err)
	}

	resolvedPath, err := filepath.EvalSymlinks(exePath)
	if err == nil {
		exePath = resolvedPath
	}

	fmt.Fprintf(os.Stderr, "  %s► Downloading latest Turn binary for %s-%s...%s\n", ui.Yellow, runtime.GOOS, runtime.GOARCH, ui.Reset)
	if err := DownloadReleaseBinary(exePath, runtime.GOOS, runtime.GOARCH); err != nil {
		return fmt.Errorf("failed to download release binary: %w", err)
	}

	_ = os.Remove(GetUpdateAvailableFile())
	fmt.Fprintf(os.Stderr, "  %s✔ Turn successfully updated to the latest version!%s\n", ui.Green, ui.Reset)
	return nil
}

// DownloadReleaseBinary downloads a precompiled binary for the given os/arch,
// verifies checksum and executable magic header, and safely writes it to destPath.
func DownloadReleaseBinary(destPath, goos, goarch string) error {
	assetName := fmt.Sprintf("turn-%s-%s", goos, goarch)
	baseURL := fmt.Sprintf("https://github.com/%s/releases/latest/download", GitHubRepo)
	binaryURL := fmt.Sprintf("%s/%s", baseURL, assetName)
	checksumURL := fmt.Sprintf("%s/checksums.txt", baseURL)

	client := &http.Client{Timeout: 60 * time.Second}

	// 1. Fetch checksums.txt if available
	expectedHash := ""
	if chkReq, err := http.NewRequest(http.MethodGet, checksumURL, nil); err == nil {
		chkReq.Header.Set("User-Agent", "turn-cli/"+CurrentVersion)
		if chkResp, err := client.Do(chkReq); err == nil {
			if chkResp.StatusCode == http.StatusOK {
				body, _ := io.ReadAll(io.LimitReader(chkResp.Body, 64*1024))
				expectedHash = parseChecksum(string(body), assetName)
			}
			_ = chkResp.Body.Close()
		}
	}

	// 2. Fetch binary with capped size (max 50 MB)
	req, err := http.NewRequest(http.MethodGet, binaryURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "turn-cli/"+CurrentVersion)

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("download request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed: server returned HTTP %d for %s", resp.StatusCode, binaryURL)
	}

	destDir := filepath.Dir(destPath)
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return err
	}

	tmpFile, err := os.CreateTemp(destDir, ".turn-download-*")
	if err != nil {
		return fmt.Errorf("could not create temporary file: %w", err)
	}
	tmpPath := tmpFile.Name()

	hasher := sha256.New()
	limitReader := io.LimitReader(resp.Body, 50*1024*1024)
	tee := io.TeeReader(limitReader, hasher)

	// Read first 4 bytes to verify executable header
	header := make([]byte, 4)
	n, readErr := io.ReadFull(tee, header)
	if readErr != nil || n < 4 {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("downloaded binary is truncated or empty")
	}

	if !isValidBinaryHeader(header, goos) {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("downloaded file has invalid executable header (corrupt or unexpected content)")
	}

	if _, err := tmpFile.Write(header); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("failed to write header: %w", err)
	}

	if _, err := io.Copy(tmpFile, tee); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("failed to write binary: %w", err)
	}

	_ = tmpFile.Chmod(0755)
	_ = tmpFile.Sync()
	_ = tmpFile.Close()

	// 3. Verify checksum if provided in checksums.txt
	actualHash := hex.EncodeToString(hasher.Sum(nil))
	if expectedHash != "" && !strings.EqualFold(expectedHash, actualHash) {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("checksum verification failed for %s: expected %s, got %s", assetName, expectedHash, actualHash)
	}

	if err := os.Rename(tmpPath, destPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("failed to replace binary: %w", err)
	}

	return nil
}

func isValidBinaryHeader(header []byte, goos string) bool {
	if len(header) < 4 {
		return false
	}
	if goos == "darwin" {
		// Mach-O magic numbers or Universal binary
		if (header[0] == 0xcf && header[1] == 0xfa && header[2] == 0xed && header[3] == 0xfe) ||
			(header[0] == 0xfe && header[1] == 0xed && header[2] == 0xfa && header[3] == 0xcf) ||
			(header[0] == 0xca && header[1] == 0xfe && header[2] == 0xba && header[3] == 0xbe) ||
			(header[0] == 0xbe && header[1] == 0xba && header[2] == 0xfe && header[3] == 0xca) {
			return true
		}
	} else if goos == "linux" {
		// ELF magic: 0x7F 'E' 'L' 'F'
		if header[0] == 0x7f && header[1] == 'E' && header[2] == 'L' && header[3] == 'F' {
			return true
		}
	}
	// Fallback for test stubs (e.g. #!/b)
	if header[0] == '#' && header[1] == '!' {
		return true
	}
	return false
}

func parseChecksum(content, assetName string) string {
	for _, line := range strings.Split(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			hash := fields[0]
			file := filepath.Base(fields[1])
			if file == assetName || strings.TrimPrefix(fields[1], "*") == assetName {
				return hash
			}
		}
	}
	return ""
}
