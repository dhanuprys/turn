package updater

import (
	"context"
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

	latestTag := strings.TrimPrefix(rel.TagName, "v")
	curTag := strings.TrimPrefix(CurrentVersion, "v")

	return &CheckStatus{
		IsGit:    false,
		UpToDate: curTag >= latestTag,
		Current:  CurrentVersion,
		Latest:   rel.TagName,
	}, nil
}

// BackgroundCheck runs silently in the background, throttled to the configured interval.
func BackgroundCheck(settings *config.Settings) error {
	if !settings.IsAutoUpdateEnabled() {
		return nil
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

	_ = os.WriteFile(checkFile, []byte(strconv.FormatInt(now, 10)), 0644)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	repoDir := ResolveRepoDir()
	status, err := CheckUpdate(ctx, repoDir)
	if err != nil {
		return err
	}

	availFile := GetUpdateAvailableFile()
	if !status.UpToDate {
		_ = os.WriteFile(availFile, []byte(status.Latest), 0644)
	} else {
		_ = os.Remove(availFile)
	}

	return nil
}

// ApplyUpdate updates Turn from git upstream or downloads the latest binary.
func ApplyUpdate(force bool) error {
	fmt.Fprintf(os.Stderr, "%s╔══════════════════════════════════════════════╗%s\n", ui.Cyan, ui.Reset)
	fmt.Fprintf(os.Stderr, "%s║%s  %s🔄 Updating Turn from GitHub...%s\n", ui.Cyan, ui.Reset, ui.Bold, ui.Reset)
	fmt.Fprintf(os.Stderr, "%s╚══════════════════════════════════════════════╝%s\n", ui.Cyan, ui.Reset)

	repoDir := ResolveRepoDir()

	if repoDir != "" && isGitRepo(repoDir) {
		return applyGitUpdate(repoDir, force)
	}

	return applyBinaryUpdate()
}

func applyGitUpdate(repoDir string, force bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	status, err := checkGitUpdate(ctx, repoDir)
	if err == nil && status.UpToDate && !force {
		fmt.Fprintf(os.Stderr, "  %s✔ Turn is already up to date (%s)!%s\n", ui.Green, status.Current, ui.Reset)
		_ = os.Remove(GetUpdateAvailableFile())
		return nil
	}

	fmt.Fprintf(os.Stderr, "  %s► Pulling latest changes from origin/main...%s\n", ui.Yellow, ui.Reset)
	pullCmd := exec.Command("git", "pull", "--ff-only", "origin", "main")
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

// DownloadReleaseBinary downloads a precompiled binary for the given os/arch and safely writes it to destPath.
func DownloadReleaseBinary(destPath, goos, goarch string) error {
	assetName := fmt.Sprintf("turn-%s-%s", goos, goarch)
	url := fmt.Sprintf("https://github.com/%s/releases/latest/download/%s", GitHubRepo, assetName)

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "turn-cli/"+CurrentVersion)

	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("download request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed: server returned HTTP %d for %s", resp.StatusCode, url)
	}

	destDir := filepath.Dir(destPath)
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return err
	}

	tmpFile := filepath.Join(destDir, fmt.Sprintf(".turn-download-%d", time.Now().UnixNano()))
	out, err := os.OpenFile(tmpFile, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
	if err != nil {
		return fmt.Errorf("could not create temporary file: %w", err)
	}

	_, copyErr := io.Copy(out, resp.Body)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(tmpFile)
		return fmt.Errorf("failed to write binary: %w", copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(tmpFile)
		return fmt.Errorf("failed to finalize binary: %w", closeErr)
	}

	if err := os.Rename(tmpFile, destPath); err != nil {
		_ = os.Remove(tmpFile)
		return fmt.Errorf("failed to replace binary: %w", err)
	}

	return nil
}
