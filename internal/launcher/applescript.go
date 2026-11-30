package launcher

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"regexp"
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

var validEnvKey = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

func quotePOSIX(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func escapeAppleScript(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, "\r", `\r`)
	s = strings.ReplaceAll(s, "\n", `\n`)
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
			if !validEnvKey.MatchString(k) {
				continue
			}
			envParts = append(envParts, fmt.Sprintf("%s=%s", k, quotePOSIX(env[k])))
		}
	}

	fullCmd := cmd
	if len(envParts) > 0 {
		fullCmd = strings.Join(envParts, " ") + " " + cmd
	}

	return fmt.Sprintf("cd %s && printf '\\033]1;%%s\\007' %s && clear && %s",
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
func Launch(ws *config.Workspace, allWorkspaces []*config.Workspace, newWindow bool, dryRun bool) error {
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

	// 2. Pre-flight port check using one coherent snapshot.
	var foreignWarnings []string
	var alreadyActive []string
	var configWarnings []string

	for _, s := range port.ScanWorkspace(ws, allWorkspaces...) {
		svcName := "—"
		if len(s.Services) > 0 {
			svcName = s.Services[0]
		}

		if s.Listening {
			proc := "owner unknown"
			if s.PID > 0 {
				proc = fmt.Sprintf("PID %d %s", s.PID, s.ProcessName)
			}
			if s.IsSelf {
				alreadyActive = append(alreadyActive, fmt.Sprintf("Port %d already active (%s) [%s]",
					s.Port, proc, svcName))
			} else {
				foreignWarnings = append(foreignWarnings, fmt.Sprintf("Port %d in use by %s [%s]",
					s.Port, proc, svcName))
			}
		}

		if s.Duplicate {
			configWarnings = append(configWarnings, fmt.Sprintf("Port %d is declared by multiple services in this workspace [%s]",
				s.Port, svcName))
		}
		if len(s.Collisions) > 0 {
			configWarnings = append(configWarnings, fmt.Sprintf("Port %d is also configured by %s [%s]",
				s.Port, strings.Join(s.Collisions, ", "), svcName))
		}
	}

	// 3. Print Banner Card to stderr
	card := ui.NewCard("⚡ Booting: " + ws.Name)
	card.Width = 86
	card.TitleColor = ui.Mint + ui.Bold
	card.BorderColor = ui.Cyan

	modeStr := "Frontmost Window"
	if newWindow {
		modeStr = "Dedicated New Window"
	}
	card.AddLine(
		fmt.Sprintf("%sWorkspace:%s %s%s%s%sMode:%s %s", ui.Slate, ui.Reset, ui.Amber+ui.Bold, ui.PadRight(ws.Key, 28), ui.Reset, ui.Slate, ui.Reset, modeStr),
		fmt.Sprintf("%sDirectory:%s %s", ui.Slate, ui.Reset, ws.Directory),
		"",
		fmt.Sprintf("%sSERVICES TO LAUNCH:%s", ui.Bold, ui.Reset),
	)

	for i, tab := range validTabs {
		treeSymbol := "├─"
		if i == len(validTabs)-1 {
			treeSymbol = "└─"
		}
		portStr := ""
		for _, svc := range ws.Services {
			if svc.Name == tab.Title && svc.Port > 0 {
				portStr = fmt.Sprintf(" :%d", svc.Port)
				break
			}
		}
		card.AddLine(fmt.Sprintf("  %s %s%s%s%s  %s%s%s",
			ui.Slate+treeSymbol+ui.Reset,
			ui.White+ui.Bold, tab.Title, ui.Reset,
			ui.Sky+portStr+ui.Reset,
			ui.Dim, tab.Command, ui.Reset,
		))
	}
	card.Render(os.Stderr)

	if len(foreignWarnings) > 0 {
		fmt.Fprintln(os.Stderr)
		warnCard := ui.NewCard("⚠ Port Conflict Warning")
		warnCard.BorderColor = ui.Amber
		warnCard.TitleColor = ui.Amber + ui.Bold
		warnCard.Width = 86
		warnCard.AddLine("Active processes from other programs or workspaces detected on required ports:")
		for _, w := range foreignWarnings {
			warnCard.AddLine(fmt.Sprintf("  %s•%s %s%s%s", ui.Rose, ui.Reset, ui.Slate, w, ui.Reset))
		}
		warnCard.AddLine("", fmt.Sprintf("%sTip: Free these ports or assign new ports via 'turn next-port' before launching.%s", ui.Amber, ui.Reset))
		warnCard.Render(os.Stderr)
	}

	if len(alreadyActive) > 0 {
		fmt.Fprintln(os.Stderr)
		infoCard := ui.NewCard("ℹ Services Already Active")
		infoCard.BorderColor = ui.Sky
		infoCard.TitleColor = ui.Sky + ui.Bold
		infoCard.Width = 86
		infoCard.AddLine(fmt.Sprintf("Detected %d service(s) already running for this workspace:", len(alreadyActive)))
		for _, s := range alreadyActive {
			infoCard.AddLine(fmt.Sprintf("  %s•%s %s%s%s", ui.Mint, ui.Reset, ui.Slate, s, ui.Reset))
		}
		infoCard.AddLine("", fmt.Sprintf("%sTip: Run 'turn off %s' first if you wish to cleanly restart them.%s", ui.Slate, ws.Key, ui.Reset))
		infoCard.Render(os.Stderr)
	}

	if len(configWarnings) > 0 {
		fmt.Fprintln(os.Stderr)
		configCard := ui.NewCard("⚠ Configuration Warnings")
		configCard.BorderColor = ui.Amber
		configCard.TitleColor = ui.Amber + ui.Bold
		configCard.Width = 86
		configCard.AddLine("Port declarations may collide before services even start:")
		for _, w := range configWarnings {
			configCard.AddLine(fmt.Sprintf("  %s•%s %s%s%s", ui.Amber, ui.Reset, ui.Slate, w, ui.Reset))
		}
		configCard.AddLine("", fmt.Sprintf("%sTip: Assign distinct ports via 'turn next-port' to avoid bind failures.%s", ui.Slate, ui.Reset))
		configCard.Render(os.Stderr)
	}

	script := BuildAppleScript(validTabs, newWindow)

	if dryRun {
		fmt.Fprintln(os.Stderr)
		scriptCard := ui.NewCard("Dry Run: Generated AppleScript")
		scriptCard.BorderColor = ui.Violet
		scriptCard.Width = 86
		for _, line := range strings.Split(script, "\n") {
			scriptCard.AddLine(ui.Dim + line + ui.Reset)
		}
		scriptCard.Render(os.Stderr)
		fmt.Fprintf(os.Stderr, "\n  %s✔ [Dry Run] Completed for: %s%s\n", ui.Mint+ui.Bold, ws.Directory, ui.Reset)
		return nil
	}

	// 4. Execute AppleScript via stdin (avoids leaking commands in process table ps aux)
	cmd := exec.Command("osascript")
	cmd.Stdin = strings.NewReader(script)
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("osascript execution failed: %w (stderr: %s)", err, errBuf.String())
	}

	fmt.Fprintf(os.Stderr, "\n  %s✔ Dispatched %d service(s) to macOS Terminal tabs%s\n", ui.Mint+ui.Bold, len(validTabs), ui.Reset)
	fmt.Fprintf(os.Stderr, "  %s➜ Redirected to: %s%s\n\n", ui.Green, ws.Directory, ui.Reset)
	return nil
}
