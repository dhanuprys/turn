package launcher

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"

	"activator/internal/config"
	"activator/internal/port"
	"activator/internal/ui"
)

// TabCommand holds the metadata for a single terminal tab.
type TabCommand struct {
	Title        string
	Directory    string
	Command      string
	ShellCommand string
}

func quotePOSIX(s string) string {
	return strings.ReplaceAll(s, "'", `'\''`)
}

func escapeAppleScript(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return s
}

// BuildShellCommand formats the command line executed in a terminal tab.
func BuildShellCommand(title string, dir string, cmd string, env map[string]string) string {
	var envParts []string
	if len(env) > 0 {
		var keys []string
		for k := range env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			envParts = append(envParts, fmt.Sprintf("%s=%q", k, env[k]))
		}
	}

	fullCmd := cmd
	if len(envParts) > 0 {
		fullCmd = strings.Join(envParts, " ") + " " + cmd
	}

	return fmt.Sprintf("cd '%s' && printf '\\033]1;%%s\\007' '%s' && clear && %s",
		quotePOSIX(dir),
		quotePOSIX(title),
		fullCmd,
	)
}

// BuildAppleScript constructs the AppleScript used to launch tabs in macOS Terminal.
func BuildAppleScript(tabs []TabCommand, newWindow bool) string {
	if len(tabs) == 0 {
		return ""
	}

	var sb strings.Builder

	sb.WriteString("tell application \"Terminal\"\n")
	sb.WriteString("    activate\n")
	sb.WriteString("    if (count of windows) is 0 then\n")
	sb.WriteString("        do script \"\"\n")
	sb.WriteString("        delay 0.3\n")
	sb.WriteString("    end if\n")
	sb.WriteString("end tell\n\n")

	firstEscaped := escapeAppleScript(tabs[0].ShellCommand)

	sb.WriteString("tell application \"Terminal\"\n")
	if newWindow {
		sb.WriteString(fmt.Sprintf("    do script \"%s\"\n", firstEscaped))
	} else {
		sb.WriteString("    tell application \"System Events\" to tell process \"Terminal\" to keystroke \"t\" using command down\n")
		sb.WriteString("    delay 0.15\n")
		sb.WriteString(fmt.Sprintf("    do script \"%s\" in selected tab of front window\n", firstEscaped))
	}
	sb.WriteString("end tell\n")

	for i := 1; i < len(tabs); i++ {
		escaped := escapeAppleScript(tabs[i].ShellCommand)
		sb.WriteString("\ntell application \"System Events\" to tell process \"Terminal\" to keystroke \"t\" using command down\n")
		sb.WriteString("delay 0.15\n")
		sb.WriteString("tell application \"Terminal\"\n")
		sb.WriteString(fmt.Sprintf("    do script \"%s\" in selected tab of front window\n", escaped))
		sb.WriteString("end tell\n")
	}

	return sb.String()
}

// Launch initiates the workspace by opening tabs in macOS Terminal.
func Launch(ws *config.Workspace, newWindow bool, dryRun bool) error {
	// 1. Directory validation & preparation
	var validTabs []TabCommand
	for _, svc := range ws.Services {
		info, err := os.Stat(svc.Directory)
		if err != nil || !info.IsDir() {
			fmt.Fprintf(os.Stderr, "  %s✖ Directory not found:%s %s %s(%s)%s\n",
				ui.Red, ui.Reset, svc.Directory, ui.Dim, svc.Name, ui.Reset)
			continue
		}

		// Merge workspace env and service env
		mergedEnv := make(map[string]string)
		for k, v := range ws.Env {
			mergedEnv[k] = v
		}
		for k, v := range svc.Env {
			mergedEnv[k] = v
		}

		shellCmd := BuildShellCommand(svc.Name, svc.Directory, svc.Command, mergedEnv)
		validTabs = append(validTabs, TabCommand{
			Title:        svc.Name,
			Directory:    svc.Directory,
			Command:      svc.Command,
			ShellCommand: shellCmd,
		})
	}

	if len(validTabs) == 0 {
		return fmt.Errorf("no valid services to launch in workspace %s", ws.Key)
	}

	// 2. Pre-flight port check
	var warnings []string
	for _, svc := range ws.Services {
		if svc.Port <= 0 {
			continue
		}
		listening, pid, proc := port.CheckPort(svc.Port)
		if listening {
			warnings = append(warnings, fmt.Sprintf("Port %d in use by PID %d (%s) [%s]",
				svc.Port, pid, proc, svc.Name))
		}
	}

	// 3. Print Banner to stderr
	fmt.Fprintf(os.Stderr, "%s╔══════════════════════════════════════════════╗%s\n", ui.Cyan, ui.Reset)
	fmt.Fprintf(os.Stderr, "%s║%s  %s⚡ Booting: %s%s\n", ui.Cyan, ui.Reset, ui.Green, ws.Name, ui.Reset)
	if newWindow {
		fmt.Fprintf(os.Stderr, "%s║%s  %sMode: Dedicated New Window%s\n", ui.Cyan, ui.Reset, ui.Dim, ui.Reset)
	}
	fmt.Fprintf(os.Stderr, "%s╚══════════════════════════════════════════════╝%s\n", ui.Cyan, ui.Reset)

	if len(warnings) > 0 {
		fmt.Fprintf(os.Stderr, "%s  ⚠ Warning: Detected active port conflicts:%s\n", ui.Yellow, ui.Reset)
		for _, w := range warnings {
			fmt.Fprintf(os.Stderr, "    %s•%s %s%s%s\n", ui.Red, ui.Reset, ui.Dim, w, ui.Reset)
		}
		fmt.Fprintf(os.Stderr, "    %sRun 'turn off %s' if you wish to clear these ports.%s\n\n", ui.Dim, ws.Key, ui.Reset)
	}

	for _, tab := range validTabs {
		fmt.Fprintf(os.Stderr, "%s  ► Launching:%s %s\n", ui.Yellow, ui.Reset, tab.Title)
	}

	script := BuildAppleScript(validTabs, newWindow)

	if dryRun {
		fmt.Fprintf(os.Stderr, "\n%s[Dry Run] Generated AppleScript:%s\n", ui.Cyan, ui.Reset)
		fmt.Fprintln(os.Stderr, script)
		fmt.Fprintf(os.Stderr, "%s✔ [Dry Run] Completed for: %s%s\n", ui.Green, ws.Directory, ui.Reset)
		fmt.Fprintf(os.Stderr, "%s════════════════════════════════════════════════%s\n", ui.Cyan, ui.Reset)
		return nil
	}

	// 4. Execute AppleScript
	cmd := exec.Command("osascript", "-e", script)
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("osascript execution failed: %w (stderr: %s)", err, errBuf.String())
	}

	fmt.Fprintf(os.Stderr, "%s  ✔ Redirected to:%s %s\n", ui.Green, ui.Reset, ws.Directory)
	fmt.Fprintf(os.Stderr, "%s════════════════════════════════════════════════%s\n", ui.Cyan, ui.Reset)
	return nil
}
