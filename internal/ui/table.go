package ui

import (
	"fmt"
	"io"
	"strings"

	"activator/internal/config"
	"activator/internal/port"
)

// PrintPortsTable formats and renders the global port allocation and conflict map.
func PrintPortsTable(w io.Writer, ports []port.PortStatus, conflicts []port.Conflict, totalWorkspaces int) {
	card := NewCard("🌐 Global Port Allocation & Conflict Map")
	card.Width = 98

	totalActive := 0
	totalCollisions := len(conflicts)

	header := fmt.Sprintf("%s  %-7s  %-30s  %-16s  %-30s%s",
		Bold, "PORT", "STATUS", "WORKSPACE", "SERVICE", Reset)
	divider := fmt.Sprintf("%s  ───────  ──────────────────────────────  ────────────────  ──────────────────────────────%s",
		DarkSlate, Reset)

	card.AddLine(header, divider)

	for _, s := range ports {
		hasConflict := len(s.Workspaces) > 1

		// 1. Port Label
		portStr := fmt.Sprintf(":%d", s.Port)
		var portCol string
		if hasConflict {
			portCol = fmt.Sprintf("%s%s%s", Red+Bold, portStr, Reset)
		} else {
			portCol = fmt.Sprintf("%s%s%s", Sky, portStr, Reset)
		}

		// 2. Status Column
		var statusCol string
		if s.Listening {
			totalActive++
			procStr := ""
			if s.PID > 0 {
				procStr = fmt.Sprintf(" (%d %s)", s.PID, s.ProcessName)
			}
			if hasConflict {
				statusCol = fmt.Sprintf("%s⚠ CONFLICT%s %s● LISTEN%s%s%s%s",
					Rose+Bold, Reset, Green+Bold, Reset, Dim, procStr, Reset)
			} else {
				statusCol = fmt.Sprintf("%s● LISTEN%s%s%s%s",
					Green+Bold, Reset, Dim, procStr, Reset)
			}
		} else {
			if hasConflict {
				statusCol = fmt.Sprintf("%s⚠ CONFLICT (%d)%s %s○ FREE%s",
					Rose+Bold, len(s.Workspaces), Reset, Dim, Reset)
			} else {
				statusCol = fmt.Sprintf("%s○ FREE%s", Dim, Reset)
			}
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

		wsColor := Amber
		svcColor := Reset
		if hasConflict {
			svcColor = Rose
		}

		line := fmt.Sprintf("  %s  %s  %s  %s",
			PadRight(portCol, 7),
			PadRight(statusCol, 30),
			PadRight(wsColor+ws0+Reset, 16),
			PadRight(svcColor+svc0+Reset, 30))
		card.AddLine(line)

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

				subLine := fmt.Sprintf("  %s  %s  %s  %s",
					strings.Repeat(" ", 7),
					strings.Repeat(" ", 30),
					PadRight(Rose+subWs+Reset, 16),
					PadRight(Rose+subSvc+Reset, 30))
				card.AddLine(subLine)
			}
		}
	}

	// Bottom summary section
	card.AddDivider()
	metrics := fmt.Sprintf("  %sMETRICS:%s  %d Ports Configured %s│%s %s%d Active%s %s│%s %s%d Conflict(s)%s %s│%s %d Workspaces",
		Bold, Reset, len(ports), Slate, Reset, Green, totalActive, Reset, Slate, Reset,
		func() string {
			if totalCollisions > 0 {
				return Rose
			}
			return Dim
		}(), totalCollisions, Reset, Slate, Reset, totalWorkspaces)
	card.AddLine(metrics)

	card.Render(w)

	if totalCollisions > 0 {
		fmt.Fprintf(w, "\n  %s⚠ Warning: %d port conflict(s) detected across your config files!%s\n", Rose+Bold, totalCollisions, Reset)
		fmt.Fprintf(w, "  %sAvoid running conflicting workspaces simultaneously, or assign distinct ports via 'turn next-port'.%s\n", Slate, Reset)
	}
}

// PrintList prints all registered workspace keys and quick usage instructions.
func PrintList(w io.Writer, workspaces []*config.Workspace) {
	card := NewCard(fmt.Sprintf("📂 Available Workspaces: (%d Registered)", len(workspaces)))
	card.Width = 98

	header := fmt.Sprintf("%s  %-18s  %-26s  %-12s  %-30s%s",
		Bold, "KEY", "WORKSPACE NAME", "SERVICES", "PORTS", Reset)
	divider := fmt.Sprintf("%s  ──────────────────  ──────────────────────────  ────────────  ──────────────────────────────%s",
		DarkSlate, Reset)

	card.AddLine(header, divider)

	for _, ws := range workspaces {
		var portList []string
		for _, svc := range ws.Services {
			if svc.Port > 0 {
				portList = append(portList, fmt.Sprintf(":%d", svc.Port))
			}
		}

		portStr := fmt.Sprintf("%s—%s", Dim, Reset)
		if len(portList) > 0 {
			if len(portList) <= 3 {
				portStr = fmt.Sprintf("%s%s%s", Sky, strings.Join(portList, ", "), Reset)
			} else {
				portStr = fmt.Sprintf("%s%s..%s%s %s(%d)%s", Sky, portList[0], portList[len(portList)-1], Reset, Dim, len(portList), Reset)
			}
		}

		svcStr := fmt.Sprintf("%d service", len(ws.Services))
		if len(ws.Services) != 1 {
			svcStr += "s"
		}

		line := fmt.Sprintf("  %s  %s  %s  %s",
			PadRight(Green+Bold+ws.Key+Reset, 18),
			PadRight(White+ws.Name+Reset, 26),
			PadRight(Slate+svcStr+Reset, 12),
			PadRight(portStr, 30))
		card.AddLine(line)
	}

	card.Render(w)

	fmt.Fprintln(w)
	fmt.Fprintf(w, "%sQUICK ACTIONS%s\n", Bold+Violet, Reset)
	fmt.Fprintf(w, "  %sturn on <workspace>%s             Boot workspace services in Terminal tabs\n", Cyan, Reset)
	fmt.Fprintf(w, "  %sturn on -w <workspace>%s          Boot workspace in a dedicated new Terminal window\n", Cyan, Reset)
	fmt.Fprintf(w, "  %sturn check <workspace>%s          Audit port availability & active process conflicts\n", Cyan, Reset)
	fmt.Fprintf(w, "  %sturn off <workspace>%s            Gracefully stop services on workspace ports\n", Cyan, Reset)
	fmt.Fprintf(w, "  %sturn ports%s                       Display global port allocation & conflict map\n", Cyan, Reset)
	fmt.Fprintf(w, "  %sturn next-port%s                   Allocate clean, conflict-free port (20000-29999)\n", Cyan, Reset)
	fmt.Fprintf(w, "  %sturn snippet <workspace> -w%s     Inject architecture snippet into AGENTS.md for AI agents\n", Cyan, Reset)
	fmt.Fprintf(w, "  %sturn examples%s                    Inspect or copy starter workspace templates\n", Cyan, Reset)
}

// PrintCheck prints the port availability audit for a single workspace.
func PrintCheck(w io.Writer, ws *config.Workspace, statuses []port.PortStatus) {
	card := NewCard("🔍 Port Audit: " + ws.Name)
	card.Width = 86

	metaLine := fmt.Sprintf("%sWorkspace:%s %s%s%s", Slate, Reset, Amber+Bold, ws.Key, Reset)
	header := fmt.Sprintf("%s  %-8s  %-24s  %-22s  %-24s%s",
		Bold, "PORT", "STATUS", "SERVICE", "PROCESS", Reset)
	divider := fmt.Sprintf("%s  ────────  ────────────────────────  ──────────────────────  ────────────────────────%s",
		DarkSlate, Reset)

	card.AddLine(metaLine, "", header, divider)

	runningCount := 0
	conflictCount := 0
	collisionCount := 0
	freeCount := 0

	for _, s := range statuses {
		svcName := "—"
		if len(s.Services) > 0 {
			svcName = s.Services[0]
		}

		portStr := fmt.Sprintf(":%d", s.Port)
		var statusCol string
		var procCol string

		hasCollision := len(s.Collisions) > 0
		if hasCollision {
			collisionCount++
		}

		if s.Listening {
			if s.IsSelf {
				runningCount++
				if hasCollision {
					statusCol = fmt.Sprintf("%s● RUNNING%s %s⚠ COLLISION%s", Green+Bold, Reset, Amber+Bold, Reset)
				} else {
					statusCol = fmt.Sprintf("%s● RUNNING%s", Green+Bold, Reset)
				}
				procCol = fmt.Sprintf("%sPID %d (%s)%s", Mint, s.PID, s.ProcessName, Reset)
			} else {
				conflictCount++
				statusCol = fmt.Sprintf("%s✖ CONFLICT%s", Rose+Bold, Reset)
				if hasCollision {
					procCol = fmt.Sprintf("%sPID %d (%s) [%s]%s", Red, s.PID, s.ProcessName, strings.Join(s.Collisions, ","), Reset)
				} else {
					procCol = fmt.Sprintf("%sPID %d (%s)%s", Red, s.PID, s.ProcessName, Reset)
				}
			}
		} else {
			freeCount++
			if hasCollision {
				colDesc := s.Collisions[0]
				if len(s.Collisions) > 1 {
					colDesc = fmt.Sprintf("%d", len(s.Collisions))
				}
				statusCol = fmt.Sprintf("%s⚠ COLLISION (%s)%s", Amber+Bold, colDesc, Reset)
				procCol = fmt.Sprintf("%s○ FREE%s", Dim, Reset)
			} else {
				statusCol = fmt.Sprintf("%s○ FREE%s", Dim, Reset)
				procCol = fmt.Sprintf("%s—%s", Dim, Reset)
			}
		}

		row := fmt.Sprintf("  %s  %s  %s  %s",
			PadRight(Sky+portStr+Reset, 8),
			PadRight(statusCol, 24),
			PadRight(White+svcName+Reset, 22),
			PadRight(procCol, 24))
		card.AddLine(row)
	}

	card.Render(w)

	// Summary messaging based on actual state
	if conflictCount > 0 {
		fmt.Fprintf(w, "\n  %s⚠ Detected %d active port conflict(s) occupied by other processes!%s\n", Rose+Bold, conflictCount, Reset)
		fmt.Fprintf(w, "  %s➜ Inspect or terminate conflicting processes, or assign distinct ports via 'turn next-port'.%s\n", Slate, Reset)
	} else if runningCount == len(statuses) && len(statuses) > 0 {
		fmt.Fprintf(w, "\n  %s✔ All %d service(s) are currently running and healthy!%s\n", Green+Bold, runningCount, Reset)
		fmt.Fprintf(w, "  %s➜ Run 'turn off %s' to stop this workspace.%s\n", Slate, ws.Key, Reset)
	} else if runningCount > 0 {
		fmt.Fprintf(w, "\n  %s● %d of %d service(s) currently running (%d stopped, clean).%s\n", Mint+Bold, runningCount, len(statuses), freeCount, Reset)
		fmt.Fprintf(w, "  %s➜ Run 'turn on %s' to launch remaining services, or 'turn off %s' to stop all.%s\n", Slate, ws.Key, ws.Key, Reset)
	} else {
		fmt.Fprintf(w, "\n  %s✔ All %d configured port(s) are clean and ready to launch!%s\n", Mint+Bold, len(statuses), Reset)
		fmt.Fprintf(w, "  %s➜ Run 'turn on %s' to boot this workspace.%s\n", Slate, ws.Key, Reset)
	}

	if collisionCount > 0 && conflictCount == 0 {
		fmt.Fprintf(w, "  %s⚠ Note: %d port(s) collide with other workspace configuration(s). Avoid running them simultaneously.%s\n", Amber, collisionCount, Reset)
	}
}

// PrintStop prints the result of stopping services in a workspace.
func PrintStop(w io.Writer, ws *config.Workspace, stoppedCount int) {
	card := NewCard("⏹ Stopping Services: " + ws.Name)
	card.BorderColor = Amber
	card.TitleColor = Amber
	card.Width = 82

	metaLine := fmt.Sprintf("%sWorkspace:%s %s%s%s", Slate, Reset, Amber+Bold, ws.Key, Reset)
	card.AddLine(metaLine, "")

	if stoppedCount > 0 {
		card.AddLine(
			fmt.Sprintf("%s✔ Stopped %d service process(es).%s", Green+Bold, stoppedCount, Reset),
			fmt.Sprintf("%sAll configured ports are now freed and ready for restart.%s", Slate, Reset),
		)
	} else {
		card.AddLine(
			fmt.Sprintf("%s○ No active services found listening on configured ports.%s", Dim, Reset),
			fmt.Sprintf("%sAll declared ports were already clean.%s", Slate, Reset),
		)
	}

	card.Render(w)
}
