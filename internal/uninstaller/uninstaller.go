package uninstaller

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"activator/internal/config"
	"activator/internal/ui"
)

// Options holds configuration for the uninstallation process.
type Options struct {
	Purge  bool // Remove ~/.config/turn (workspace definitions and settings)
	Yes    bool // Skip confirmation prompts
	DryRun bool // Show what would be removed without making changes
}

// ShellConfigPatterns matches Turn / Activator shell integration lines.
var shellPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(turn\s+init|turn\.sh|bin/turn|activator/workspace\.sh)`),
	regexp.MustCompile(`(?i)^\s*#\s*turn\s*[-—]`),
	regexp.MustCompile(`(?i)^\s*#.*turn\.sh`),
}

// CandidateShellFiles returns standard shell rc and profile files in the user's home directory.
func CandidateShellFiles() []string {
	home := config.ExpandPath("~")
	candidates := []string{
		filepath.Join(home, ".zshrc"),
		filepath.Join(home, ".bashrc"),
		filepath.Join(home, ".zprofile"),
		filepath.Join(home, ".bash_profile"),
		filepath.Join(home, ".profile"),
	}

	var existing []string
	for _, f := range candidates {
		if fi, err := os.Stat(f); err == nil && !fi.IsDir() {
			existing = append(existing, f)
		}
	}
	return existing
}

// CleanShellConfigFile removes Turn-related configuration lines from the given file.
// Preserves original file permissions, creates a .bak backup before modification,
// and writes atomically.
// Returns true if modifications were made (or would be made in dry-run mode).
func CleanShellConfigFile(path string, dryRun bool) (bool, []string, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return false, nil, err
	}
	originalPerms := fi.Mode().Perm()

	content, err := os.ReadFile(path)
	if err != nil {
		return false, nil, err
	}

	lines := strings.Split(string(content), "\n")
	var kept []string
	var removed []string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		matches := false
		for _, re := range shellPatterns {
			if re.MatchString(trimmed) {
				matches = true
				break
			}
		}

		if matches {
			removed = append(removed, line)
		} else {
			kept = append(kept, line)
		}
	}

	if len(removed) == 0 {
		return false, nil, nil
	}

	if !dryRun {
		// 1. Create a backup file (.bak) before modifying
		backupPath := path + ".bak"
		_ = os.WriteFile(backupPath, content, originalPerms)

		// 2. Write atomically via temporary file in the same directory
		dir := filepath.Dir(path)
		tmpFile, err := os.CreateTemp(dir, ".turn-clean-*.tmp")
		if err != nil {
			return false, removed, fmt.Errorf("failed to create temp file: %w", err)
		}
		tmpPath := tmpFile.Name()

		newContent := strings.Join(kept, "\n")
		if _, err := tmpFile.WriteString(newContent); err != nil {
			_ = tmpFile.Close()
			_ = os.Remove(tmpPath)
			return false, removed, fmt.Errorf("failed to write temp file: %w", err)
		}
		if err := tmpFile.Chmod(originalPerms); err != nil {
			_ = tmpFile.Close()
			_ = os.Remove(tmpPath)
			return false, removed, fmt.Errorf("failed to set permissions on temp file: %w", err)
		}
		if err := tmpFile.Sync(); err != nil {
			_ = tmpFile.Close()
			_ = os.Remove(tmpPath)
			return false, removed, fmt.Errorf("failed to sync temp file: %w", err)
		}
		if err := tmpFile.Close(); err != nil {
			_ = os.Remove(tmpPath)
			return false, removed, fmt.Errorf("failed to close temp file: %w", err)
		}

		if err := os.Rename(tmpPath, path); err != nil {
			_ = os.Remove(tmpPath)
			return false, removed, fmt.Errorf("failed to atomically update %s: %w", path, err)
		}
	}

	return true, removed, nil
}

// Uninstall executes the uninstallation process according to the provided options.
func Uninstall(opts Options) error {
	card := ui.NewCard("🗑️  Turn Uninstaller")
	card.BorderColor = ui.Rose
	card.TitleColor = ui.Rose + ui.Bold
	card.Width = 72
	card.Render(os.Stderr)

	if opts.DryRun {
		fmt.Fprintf(os.Stderr, "  %s[DRY RUN] Previewing uninstallation changes without modifying system...%s\n\n", ui.Yellow, ui.Reset)
	}

	if !opts.Yes && !opts.DryRun {
		fmt.Fprintf(os.Stderr, "%sAre you sure you want to uninstall Turn? [y/N]: %s", ui.Bold, ui.Reset)
		reader := bufio.NewReader(os.Stdin)
		input, _ := reader.ReadString('\n')
		input = strings.TrimSpace(strings.ToLower(input))
		if input != "y" && input != "yes" {
			fmt.Fprintf(os.Stderr, "  %s✖ Uninstallation cancelled.%s\n", ui.Yellow, ui.Reset)
			return nil
		}

		if !opts.Purge {
			configDir := config.ExpandPath("~/.config/turn")
			if fi, err := os.Stat(configDir); err == nil && fi.IsDir() {
				fmt.Fprintf(os.Stderr, "%sDo you also want to remove your workspace configurations in ~/.config/turn? [y/N]: %s", ui.Bold, ui.Reset)
				inputPurge, _ := reader.ReadString('\n')
				inputPurge = strings.TrimSpace(strings.ToLower(inputPurge))
				if inputPurge == "y" || inputPurge == "yes" {
					opts.Purge = true
				}
			}
		}
		fmt.Fprintln(os.Stderr)
	}

	// 1. Clean shell rc files
	fmt.Fprintf(os.Stderr, "  %s► Checking shell configuration files...%s\n", ui.Cyan, ui.Reset)
	shellFiles := CandidateShellFiles()
	cleanedCount := 0
	for _, f := range shellFiles {
		modified, removed, err := CleanShellConfigFile(f, opts.DryRun)
		if err != nil {
			fmt.Fprintf(os.Stderr, "    %s✖ Failed to inspect %s: %v%s\n", ui.Red, f, err, ui.Reset)
			continue
		}
		if modified {
			cleanedCount++
			if opts.DryRun {
				fmt.Fprintf(os.Stderr, "    %s[dry-run] Would remove from %s:%s\n", ui.Yellow, f, ui.Reset)
				for _, line := range removed {
					fmt.Fprintf(os.Stderr, "      %s- %s%s\n", ui.Dim, line, ui.Reset)
				}
			} else {
				fmt.Fprintf(os.Stderr, "    %s✔ Cleaned shell integration from %s%s\n", ui.Green, f, ui.Reset)
			}
		}
	}
	if cleanedCount == 0 {
		fmt.Fprintf(os.Stderr, "    %s○ No Turn entries found in shell rc files.%s\n", ui.Dim, ui.Reset)
	}

	// 2. Remove runtime state files
	configDir := config.ExpandPath("~/.config/turn")
	updateAvailable := filepath.Join(configDir, ".update_available")
	lastCheck := filepath.Join(configDir, ".last_update_check")

	for _, stateFile := range []string{updateAvailable, lastCheck} {
		if _, err := os.Stat(stateFile); err == nil {
			if opts.DryRun {
				fmt.Fprintf(os.Stderr, "    %s[dry-run] Would remove state file: %s%s\n", ui.Yellow, stateFile, ui.Reset)
			} else {
				_ = os.Remove(stateFile)
				fmt.Fprintf(os.Stderr, "    %s✔ Removed %s%s\n", ui.Green, stateFile, ui.Reset)
			}
		}
	}

	// 3. Purge personal configs if requested
	if opts.Purge {
		if fi, err := os.Stat(configDir); err == nil && fi.IsDir() {
			if opts.DryRun {
				fmt.Fprintf(os.Stderr, "    %s[dry-run] Would delete directory: %s%s\n", ui.Yellow, configDir, ui.Reset)
			} else {
				if err := os.RemoveAll(configDir); err != nil {
					fmt.Fprintf(os.Stderr, "    %s✖ Failed to delete %s: %v%s\n", ui.Red, configDir, err, ui.Reset)
				} else {
					fmt.Fprintf(os.Stderr, "    %s✔ Deleted workspace configurations at %s%s\n", ui.Green, configDir, ui.Reset)
				}
			}
		}
	} else {
		if fi, err := os.Stat(configDir); err == nil && fi.IsDir() {
			fmt.Fprintf(os.Stderr, "    %sℹ Kept workspace configs at %s (use --purge to delete)%s\n", ui.Dim, configDir, ui.Reset)
		}
	}

	// 4. Clean binary and installation directory if located in standard ~/.turn
	homeTurn := config.ExpandPath("~/.turn")
	if fi, err := os.Stat(homeTurn); err == nil && fi.IsDir() {
		if opts.DryRun {
			fmt.Fprintf(os.Stderr, "    %s[dry-run] Would delete installation folder: %s%s\n", ui.Yellow, homeTurn, ui.Reset)
		} else {
			if err := os.RemoveAll(homeTurn); err != nil {
				fmt.Fprintf(os.Stderr, "    %s✖ Failed to remove %s: %v%s\n", ui.Red, homeTurn, err, ui.Reset)
			} else {
				fmt.Fprintf(os.Stderr, "    %s✔ Removed Turn installation directory at %s%s\n", ui.Green, homeTurn, ui.Reset)
			}
		}
	}

	// 5. Binary cleanup for current executable
	if exePath, err := os.Executable(); err == nil {
		resolved, err := filepath.EvalSymlinks(exePath)
		if err == nil {
			exePath = resolved
		}
		// Only remove if not already deleted with ~/.turn
		if _, err := os.Stat(exePath); err == nil {
			// Also check for companion symlink 'activator' in same directory
			exeDir := filepath.Dir(exePath)
			symlinkPath := filepath.Join(exeDir, "activator")

			if opts.DryRun {
				fmt.Fprintf(os.Stderr, "    %s[dry-run] Would remove binary: %s%s\n", ui.Yellow, exePath, ui.Reset)
				if _, err := os.Lstat(symlinkPath); err == nil {
					fmt.Fprintf(os.Stderr, "    %s[dry-run] Would remove symlink: %s%s\n", ui.Yellow, symlinkPath, ui.Reset)
				}
			} else {
				_ = os.Remove(symlinkPath)
				_ = os.Remove(exePath)
				fmt.Fprintf(os.Stderr, "    %s✔ Removed binary %s%s\n", ui.Green, exePath, ui.Reset)
			}
		}
	}

	fmt.Fprintln(os.Stderr)
	if opts.DryRun {
		fmt.Fprintf(os.Stderr, "  %s✔ Dry run complete. No files were modified.%s\n", ui.Green, ui.Reset)
	} else {
		fmt.Fprintf(os.Stderr, "  %s✔ Turn has been successfully uninstalled.%s\n", ui.Green, ui.Reset)
		fmt.Fprintf(os.Stderr, "  %sPlease restart your terminal or run 'source ~/.zshrc' (or ~/.bashrc) to apply changes.%s\n", ui.Dim, ui.Reset)
	}

	return nil
}
