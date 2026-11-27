package ui

import (
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"activator/internal/config"
	"activator/internal/port"
)

// padRight pads a string with spaces up to the target visual width.
func padRight(s string, width int) string {
	length := utf8.RuneCountInString(s)
	if length >= width {
		return s
	}
	return s + strings.Repeat(" ", width-length)
}

// PrintPortsTable formats and renders the global port allocation and conflict map.
func PrintPortsTable(w io.Writer, ports []port.PortStatus, conflicts []port.Conflict, totalWorkspaces int) {
	fmt.Fprintf(w, "%s╔══════════════════════════════════════════════════════════════════════════════════════════╗%s\n", Cyan, Reset)
	fmt.Fprintf(w, "%s║%s  %s🌐 Global Port Allocation & Conflict Map%s\n", Cyan, Reset, Bold, Reset)
	fmt.Fprintf(w, "%s╚══════════════════════════════════════════════════════════════════════════════════════════╝%s\n", Cyan, Reset)

	fmt.Fprintf(w, "  %s%-7s  %-30s  %-16s  %-30s%s\n", Bold, "PORT", "STATUS", "WORKSPACE", "SERVICE", Reset)
	fmt.Fprintf(w, "%s  ──────  ──────────────────────────────  ────────────────  ──────────────────────────────%s\n", Dim, Reset)

	totalActive := 0
	totalCollisions := len(conflicts)

	for _, s := range ports {
		hasConflict := len(s.Workspaces) > 1

		// 1. Port Label
		portStr := fmt.Sprintf(":%d", s.Port)
		portPadded := padRight(portStr, 7)
		var portCol string
		if hasConflict {
			portCol = fmt.Sprintf("%s%s%s", Red, portPadded, Reset)
		} else {
			portCol = fmt.Sprintf("%s%s%s", Cyan, portPadded, Reset)
		}

		// 2. Status Column
		var statusCol string
		var statusVisLen int
		if s.Listening {
			totalActive++
			procStr := ""
			if s.PID > 0 {
				procStr = fmt.Sprintf(" (%d %s)", s.PID, s.ProcessName)
			}
			if hasConflict {
				// ⚠ CONFLICT ● LISTEN (pid proc)
				visText := fmt.Sprintf("⚠ CONFLICT ● LISTEN%s", procStr)
				statusVisLen = utf8.RuneCountInString(visText)
				statusCol = fmt.Sprintf("%s⚠ CONFLICT%s %s● LISTEN%s%s%s%s",
					Red, Reset, Green, Reset, Dim, procStr, Reset)
			} else {
				// ● LISTEN (pid proc)
				visText := fmt.Sprintf("● LISTEN%s", procStr)
				statusVisLen = utf8.RuneCountInString(visText)
				statusCol = fmt.Sprintf("%s● LISTEN%s%s%s%s",
					Green, Reset, Dim, procStr, Reset)
			}
		} else {
			if hasConflict {
				visText := fmt.Sprintf("⚠ CONFLICT (%d) ○ FREE", len(s.Workspaces))
				statusVisLen = utf8.RuneCountInString(visText)
				statusCol = fmt.Sprintf("%s⚠ CONFLICT (%d)%s %s○ FREE%s",
					Red, len(s.Workspaces), Reset, Dim, Reset)
			} else {
				visText := "○ FREE"
				statusVisLen = utf8.RuneCountInString(visText)
				statusCol = fmt.Sprintf("%s○ FREE%s", Dim, Reset)
			}
		}

		paddingNeeded := 30 - statusVisLen
		if paddingNeeded > 0 {
			statusCol += strings.Repeat(" ", paddingNeeded)
		}

		// 3. Workspace & Service columns
		ws0 := ""
		if len(s.Workspaces) > 0 {
			ws0 = s.Workspaces[0]
		}
		svc0 := ""
		if len(s.Services) > 0 {
			svc0 = s.Services[0]
		}

		ws0Padded := padRight(ws0, 16)
		svc0Padded := padRight(svc0, 30)

		wsColor := Yellow
		svcColor := Reset
		if hasConflict {
			svcColor = Red
		}

		fmt.Fprintf(w, "  %s  %s  %s%s%s  %s%s%s\n",
			portCol, statusCol, wsColor, ws0Padded, Reset, svcColor, svc0Padded, Reset)

		// Print subsequent conflicting workspaces/services on indented rows
		if hasConflict {
			count := len(s.Workspaces)
			if len(s.Services) > count {
				count = len(s.Services)
			}
			for i := 1; i < count; i++ {
				subWs := ""
				if i < len(s.Workspaces) {
					subWs = s.Workspaces[i]
				}
				subSvc := ""
				if i < len(s.Services) {
					subSvc = s.Services[i]
				}

				emptyPort := strings.Repeat(" ", 7)
				emptyStatus := strings.Repeat(" ", 30)
				subWsPadded := padRight(subWs, 16)
				subSvcPadded := padRight(subSvc, 30)

				fmt.Fprintf(w, "  %s  %s  %s%s%s  %s%s%s\n",
					emptyPort, emptyStatus, Red, subWsPadded, Reset, Red, subSvcPadded, Reset)
			}
		}
	}

	fmt.Fprintf(w, "%s  ──────  ──────────────────────────────  ────────────────  ──────────────────────────────%s\n", Dim, Reset)
	fmt.Fprintf(w, "  %sTotal Ports:%s %d across %d workspaces | %sActive:%s %d | %sConflicts:%s %d\n",
		Dim, Reset, len(ports), totalWorkspaces, Dim, Reset, totalActive, Dim, Reset, totalCollisions)

	if totalCollisions > 0 {
		fmt.Fprintf(w, "\n  %s⚠ Warning: %d port conflict(s) detected across your config files!%s\n", Red, totalCollisions, Reset)
		fmt.Fprintf(w, "  %sAvoid running conflicting workspaces simultaneously, or assign distinct ports.%s\n", Dim, Reset)
	}

	fmt.Fprintf(w, "%s════════════════════════════════════════════════════════════════════════════════════════════%s\n", Cyan, Reset)
}

// PrintList prints all registered workspace keys and quick usage instructions.
func PrintList(w io.Writer, workspaces []*config.Workspace) {
	fmt.Fprintf(w, "%sAvailable Workspaces:%s\n", Cyan, Reset)
	for _, ws := range workspaces {
		fmt.Fprintf(w, "  %s%s%s\n", Green, ws.Key, Reset)
	}
	fmt.Fprintln(w)
	fmt.Fprintf(w, "%sCommands:%s\n", Dim, Reset)
	fmt.Fprintf(w, "  %sturn on <workspace>%s             Boot workspace services in Terminal tabs\n", Cyan, Reset)
	fmt.Fprintf(w, "  %sturn on -w <workspace>%s          Boot workspace in a dedicated new Terminal window\n", Cyan, Reset)
	fmt.Fprintf(w, "  %sturn off <workspace>%s            Gracefully stop services on workspace ports\n", Cyan, Reset)
	fmt.Fprintf(w, "  %sturn check <workspace>%s          Audit port availability for workspace\n", Cyan, Reset)
	fmt.Fprintf(w, "  %sturn snippet <workspace> -w%s     Inject architecture snippet into AGENTS.md for AI agents\n", Cyan, Reset)
	fmt.Fprintf(w, "  %sturn ports%s                       Display global port map & detect cross-workspace conflicts\n", Cyan, Reset)
	fmt.Fprintf(w, "  %sturn next-port%s                   Allocate clean, conflict-free port from safe range (20000-29999)\n", Cyan, Reset)
	fmt.Fprintf(w, "  %sturn examples%s                    Inspect or copy starter workspace templates\n", Cyan, Reset)
}

// PrintCheck prints the port availability audit for a single workspace.
func PrintCheck(w io.Writer, ws *config.Workspace, statuses []port.PortStatus) {
	fmt.Fprintf(w, "%s╔══════════════════════════════════════════════╗%s\n", Cyan, Reset)
	fmt.Fprintf(w, "%s║%s  %s🔍 Port Audit: %s%s\n", Cyan, Reset, Cyan, ws.Name, Reset)
	fmt.Fprintf(w, "%s╚══════════════════════════════════════════════╝%s\n", Cyan, Reset)

	conflicts := 0
	for _, s := range statuses {
		svcName := ""
		if len(s.Services) > 0 {
			svcName = s.Services[0]
		}
		if s.Listening {
			conflicts++
			fmt.Fprintf(w, "  %s✖ Port %d IN USE%s by PID %d (%s) %s[%s]%s\n",
				Red, s.Port, Reset, s.PID, s.ProcessName, Dim, svcName, Reset)
		} else {
			fmt.Fprintf(w, "  %s✔ Port %d FREE%s %s[%s]%s\n",
				Green, s.Port, Reset, Dim, svcName, Reset)
		}
	}

	if conflicts > 0 {
		fmt.Fprintf(w, "\n  %sTip: Run 'turn off %s' to stop conflicting services.%s\n",
			Yellow, ws.Key, Reset)
	}
	fmt.Fprintf(w, "%s════════════════════════════════════════════════%s\n", Cyan, Reset)
}

// PrintStop prints the result of stopping services in a workspace.
func PrintStop(w io.Writer, ws *config.Workspace, stoppedCount int) {
	fmt.Fprintf(w, "%s╔══════════════════════════════════════════════╗%s\n", Cyan, Reset)
	fmt.Fprintf(w, "%s║%s  %s⏹ Stopping Services: %s%s\n", Cyan, Reset, Yellow, ws.Name, Reset)
	fmt.Fprintf(w, "%s╚══════════════════════════════════════════════╝%s\n", Cyan, Reset)

	if stoppedCount > 0 {
		fmt.Fprintf(w, "  %s✔ Stopped %d service process(es).%s\n", Green, stoppedCount, Reset)
	} else {
		fmt.Fprintf(w, "  %s✔ No active services found listening on configured ports.%s\n", Dim, Reset)
	}
	fmt.Fprintf(w, "%s════════════════════════════════════════════════%s\n", Cyan, Reset)
}
