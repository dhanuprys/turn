package ui

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"activator/internal/config"
	"activator/internal/port"
)

// PrintPortsTable formats and renders the global port allocation and conflict map.
func PrintPortsTable(w io.Writer, ports []port.PortStatus, conflicts []port.Conflict, totalWorkspaces int) {
	card := NewCard("🌐 Global Port Allocation & Conflict Map")
	card.Width = 98

	totalActive := 0
	ownedActive := 0
	foreignActive := 0
	totalDuplicate := 0
	totalCollisions := len(conflicts)

	header := fmt.Sprintf("%s  %-7s  %-30s  %-16s  %-30s%s",
		Bold, "PORT", "STATUS", "WORKSPACE", "SERVICE", Reset)
	divider := fmt.Sprintf("%s  ───────  ──────────────────────────────  ────────────────  ──────────────────────────────%s",
		DarkSlate, Reset)

	card.AddLine(header, divider)

	for _, s := range ports {
		hasConflict := len(s.Workspaces) > 1 || (s.Restricted && len(s.Workspaces) > 0)
		marked := hasConflict || s.Duplicate
		if s.Duplicate {
			totalDuplicate++
		}

		// 1. Port Label
		portStr := fmt.Sprintf(":%d", s.Port)
		portCol := Sky + portStr + Reset
		if marked {
			portCol = Red + Bold + portStr + Reset
		} else if s.Restricted {
			portCol = Amber + portStr + Reset
		}

		// 2. Status Column
		var statusCol string
		switch {
		case s.Listening && s.IsSelf:
			totalActive++
			ownedActive++
			procStr := ""
			if s.PID > 0 {
				procStr = fmt.Sprintf(" (%d %s)", s.PID, s.ProcessName)
			}
			statusCol = Green + Bold + "● RUNNING" + Reset + Dim + procStr + Reset
		case s.Listening && s.Restricted && len(s.Workspaces) == 0:
			totalActive++
			foreignActive++
			procStr := " (owner unknown)"
			if s.PID > 0 {
				procStr = fmt.Sprintf(" (%d %s)", s.PID, s.ProcessName)
			}
			statusCol = Amber + Bold + "🔒 RESTRICTED" + Reset + Dim + procStr + Reset
		case s.Listening && s.PID > 0:
			totalActive++
			foreignActive++
			statusCol = Rose + Bold + "✖ FOREIGN" + Reset + Dim +
				fmt.Sprintf(" (%d %s)", s.PID, s.ProcessName) + Reset
		case s.Listening:
			totalActive++
			foreignActive++
			statusCol = Rose + Bold + "✖ FOREIGN" + Reset + Dim + " (owner unknown)" + Reset
		case s.Duplicate:
			statusCol = Amber + Bold + "⚠ DUPLICATE" + Reset + " " + Dim + "○ FREE" + Reset
		case s.Restricted && len(s.Workspaces) == 0:
			statusCol = Amber + Bold + "🔒 RESTRICTED" + Reset + " " + Dim + "○ FREE" + Reset
		case hasConflict:
			count := len(s.Workspaces)
			if s.Restricted {
				count++
			}
			statusCol = Amber + Bold + fmt.Sprintf("⚠ COLLISION (%d)", count) + Reset + " " + Dim + "○ FREE" + Reset
		default:
			statusCol = Dim + "○ FREE" + Reset
		}

		// 3. Declarations, owner first so the main row is truthful.
		type decl struct{ workspace, service string }
		var decls []decl
		for _, d := range s.Declarations {
			decls = append(decls, decl{d.Workspace, d.Service})
		}
		if len(decls) == 0 {
			count := len(s.Workspaces)
			if len(s.Services) > count {
				count = len(s.Services)
			}
			for i := 0; i < count; i++ {
				d := decl{}
				if i < len(s.Workspaces) {
					d.workspace = s.Workspaces[i]
				}
				if i < len(s.Services) {
					d.service = s.Services[i]
				}
				decls = append(decls, d)
			}
		}
		if s.OwnerWorkspace != "" {
			sort.SliceStable(decls, func(i, j int) bool {
				return decls[i].workspace == s.OwnerWorkspace && decls[j].workspace != s.OwnerWorkspace
			})
		}
		if s.Restricted {
			label := s.RestrictedBy
			if label == "" {
				label = "restricted"
			}
			decls = append(decls, decl{workspace: "[restricted]", service: label})
		}

		ws0, svc0 := "", ""
		if len(decls) > 0 {
			ws0, svc0 = decls[0].workspace, decls[0].service
		}

		wsColor := Amber
		if s.Listening && s.IsSelf {
			wsColor = Mint
		} else if s.Listening && !s.Restricted {
			wsColor = Rose
		}

		line := fmt.Sprintf("  %s  %s  %s  %s",
			PadRight(portCol, 7),
			PadRight(statusCol, 30),
			PadRight(wsColor+ws0+Reset, 16),
			PadRight(White+svc0+Reset, 30))
		card.AddLine(line)

		// Show every additional declaration (other workspaces, duplicates, or restricted entry).
		if len(decls) > 1 {
			subColor := Rose
			if s.Duplicate && !hasConflict {
				subColor = Amber
			}
			for i := 1; i < len(decls); i++ {
				rowColor := subColor
				if decls[i].workspace == "[restricted]" && !hasConflict {
					rowColor = Amber
				}
				subLine := fmt.Sprintf("  %s  %s  %s  %s",
					strings.Repeat(" ", 7),
					strings.Repeat(" ", 30),
					PadRight(rowColor+decls[i].workspace+Reset, 16),
					PadRight(rowColor+decls[i].service+Reset, 30))
				card.AddLine(subLine)
			}
		}
	}

	// Bottom summary section
	card.AddDivider()
	metrics := fmt.Sprintf("  %sMETRICS:%s  %d Ports %s│%s %s%d Active%s (%d own / %d foreign) %s│%s %s%d Conflict(s)%s %s│%s %d Workspaces",
		Bold, Reset, len(ports), Slate, Reset, Green, totalActive, Reset,
		ownedActive, foreignActive, Slate, Reset,
		func() string {
			if totalCollisions > 0 {
				return Rose
			}
			return Dim
		}(), totalCollisions, Reset, Slate, Reset, totalWorkspaces)
	card.AddLine(metrics)

	card.Render(w)

	if foreignActive > 0 {
		fmt.Fprintf(w, "\n  %s⚠ %d listening port(s) are held by processes outside your workspace configs.%s\n", Rose+Bold, foreignActive, Reset)
		fmt.Fprintf(w, "  %sInspect them or assign distinct ports via 'turn next-port'.%s\n", Slate, Reset)
	}
	if totalCollisions > 0 {
		fmt.Fprintf(w, "\n  %s⚠ Warning: %d port conflict(s) detected across your config files!%s\n", Rose+Bold, totalCollisions, Reset)
		fmt.Fprintf(w, "  %sAvoid running conflicting workspaces simultaneously, or assign distinct ports via 'turn next-port'.%s\n", Slate, Reset)
	}
	if totalDuplicate > 0 {
		fmt.Fprintf(w, "\n  %s⚠ %d port(s) are declared more than once within the same workspace.%s\n", Amber+Bold, totalDuplicate, Reset)
	}
}

// PrintList prints all registered workspace keys and quick usage instructions.
// When validateDirs is true, each workspace's configured Directory is checked on disk
// and a DIRECTORY status column plus a missing-directory summary is shown.
func PrintList(w io.Writer, workspaces []*config.Workspace, validateDirs bool) {
	card := NewCard(fmt.Sprintf("📂 Available Workspaces: (%d Registered)", len(workspaces)))
	card.Width = 98

	header := fmt.Sprintf("%s  %-18s  %-26s  %-12s  %-30s%s",
		Bold, "KEY", "WORKSPACE NAME", "SERVICES", "PORTS", Reset)
	divider := fmt.Sprintf("%s  ──────────────────  ──────────────────────────  ────────────  ──────────────────────────────%s",
		DarkSlate, Reset)

	card.AddLine(header, divider)

	dirIssues := config.ValidateWorkspaces(workspaces)
	issueByKey := make(map[string]config.WorkspaceDirIssue)
	for _, issue := range dirIssues {
		issueByKey[issue.Key] = issue
	}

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

		dirStatus := ""
		if validateDirs {
			if issue, ok := issueByKey[ws.Key]; ok {
				dirStatus = fmt.Sprintf("%s✖ MISSING%s  %s", Rose+Bold, Reset, issue.Directory)
			} else if ws.Directory == "" {
				dirStatus = fmt.Sprintf("%s⚠ UNSET%s", Amber+Bold, Reset)
			} else {
				dirStatus = fmt.Sprintf("%s✔ EXISTS%s  %s", Mint+Bold, Reset, ws.Directory)
			}
		}

		line := fmt.Sprintf("  %s  %s  %s  %s  %s",
			PadRight(Green+Bold+ws.Key+Reset, 18),
			PadRight(White+ws.Name+Reset, 26),
			PadRight(Slate+svcStr+Reset, 12),
			PadRight(portStr, 30),
			dirStatus,
		)
		card.AddLine(line)
	}

	card.Render(w)

	if validateDirs && len(dirIssues) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintf(w, "%s⚠ WORKSPACES WITH MISSING OR INVALID DIRECTORIES (%d)%s\n", Rose+Bold, len(dirIssues), Reset)
		for _, issue := range dirIssues {
			fmt.Fprintf(w, "  %s•%s %s → %s (%s)%s\n", Rose, Reset, White+issue.Key+Reset, Slate+issue.Directory+Reset, issue.Reason, Reset)
		}
		fmt.Fprintf(w, "  %s➜ Fix the 'directory' field in the workspace YAML or remove the stale config.%s\n", Slate, Reset)
	}

	fmt.Fprintln(w)
	fmt.Fprintf(w, "%sQUICK ACTIONS%s\n", Bold+Violet, Reset)
	fmt.Fprintf(w, "  %sturn on <workspace>%s             Boot workspace services in Terminal tabs\n", Cyan, Reset)
	fmt.Fprintf(w, "  %sturn on -w <workspace>%s          Boot workspace in a dedicated new Terminal window\n", Cyan, Reset)
	fmt.Fprintf(w, "  %sturn check <workspace>%s          Audit port availability & active process conflicts\n", Cyan, Reset)
	fmt.Fprintf(w, "  %sturn off <workspace>%s            Gracefully stop services on workspace ports\n", Cyan, Reset)
	fmt.Fprintf(w, "  %sturn ports%s                       Display global port allocation & conflict map\n", Cyan, Reset)
	fmt.Fprintf(w, "  %sturn next-port%s                   Allocate clean, conflict-free port (20000-29999)\n", Cyan, Reset)
	fmt.Fprintf(w, "  %sturn snippet <workspace> -w%s     Inject architecture snippet into AGENTS.md for AI agents\n", Cyan, Reset)
	fmt.Fprintf(w, "  %sturn example%s                     Inspect or copy starter workspace templates\n", Cyan, Reset)
}

// PrintCheck prints the port availability audit for a single workspace.
func PrintCheck(w io.Writer, ws *config.Workspace, statuses []port.PortStatus) {
	card := NewCard("🔍 Port Audit: " + ws.Name)
	card.Width = 86

	metaLine := fmt.Sprintf("%sWorkspace:%s %s%s%s", Slate, Reset, Amber+Bold, ws.Key, Reset)
	if ws.TotalServices > len(ws.Services) {
		metaLine += fmt.Sprintf("  %s(%d of %d service(s))%s", Dim, len(ws.Services), ws.TotalServices, Reset)
	}
	header := fmt.Sprintf("%s  %-8s  %-24s  %-22s  %-24s%s",
		Bold, "PORT", "STATUS", "SERVICE", "PROCESS", Reset)
	divider := fmt.Sprintf("%s  ────────  ────────────────────────  ──────────────────────  ────────────────────────%s",
		DarkSlate, Reset)

	card.AddLine(metaLine, "", header, divider)

	runningCount := 0
	conflictCount := 0
	collisionCount := 0
	duplicateCount := 0
	restrictedCount := 0
	freeCount := 0
	portCount := 0

	for _, s := range statuses {
		svcName := "—"
		if len(s.Services) > 0 {
			svcName = s.Services[0]
		}

		portCol := Dim + "—" + Reset
		if s.Port > 0 {
			portCount++
			portCol = Sky + fmt.Sprintf(":%d", s.Port) + Reset
		}
		var statusCol string
		var procCol string

		hasCollision := len(s.Collisions) > 0
		if hasCollision {
			collisionCount++
		}
		if s.Duplicate {
			duplicateCount++
		}
		if s.Restricted {
			restrictedCount++
		}

		if s.Listening {
			if s.IsSelf {
				runningCount++
				suffix := ""
				if s.Duplicate {
					suffix = " " + Amber + Bold + "⚠ DUPLICATE" + Reset
				} else if s.Restricted {
					suffix = " " + Amber + Bold + "⚠ RESTRICTED" + Reset
				} else if hasCollision {
					suffix = " " + Amber + Bold + "⚠ COLLISION" + Reset
				}
				statusCol = Green + Bold + "● RUNNING" + Reset + suffix
				if s.PID > 0 {
					procCol = Mint + fmt.Sprintf("PID %d (%s)", s.PID, s.ProcessName) + Reset
				} else {
					procCol = Dim + "owner unknown; try sudo" + Reset
				}
			} else {
				conflictCount++
				statusCol = Rose + Bold + "✖ CONFLICT" + Reset
				if s.Duplicate {
					statusCol += " " + Amber + "⚠ DUP" + Reset
				}
				if s.PID > 0 {
					var tags []string
					tags = append(tags, s.Collisions...)
					if s.Restricted && s.RestrictedBy != "" {
						tags = append(tags, s.RestrictedBy)
					} else if s.Restricted {
						tags = append(tags, "restricted")
					}
					if len(tags) > 0 {
						procCol = Red + fmt.Sprintf("PID %d (%s) [%s]", s.PID, s.ProcessName, strings.Join(tags, ",")) + Reset
					} else {
						procCol = Red + fmt.Sprintf("PID %d (%s)", s.PID, s.ProcessName) + Reset
					}
				} else {
					procCol = Dim + "owner unknown; try sudo" + Reset
				}
			}
		} else {
			freeCount++
			switch {
			case s.Port <= 0:
				statusCol = Dim + "○ STOPPED" + Reset
				procCol = Dim + "no port" + Reset
			case s.Duplicate:
				statusCol = Amber + Bold + "⚠ DUPLICATE" + Reset
				procCol = Dim + "○ FREE" + Reset
			case s.Restricted:
				label := s.RestrictedBy
				if label == "" {
					label = "restricted"
				}
				statusCol = Amber + Bold + "⚠ RESTRICTED" + Reset
				procCol = Dim + "○ FREE " + Reset + Amber + "[" + label + "]" + Reset
			case hasCollision:
				colDesc := s.Collisions[0]
				if len(s.Collisions) > 1 {
					colDesc = fmt.Sprintf("%d", len(s.Collisions))
				}
				statusCol = Amber + Bold + fmt.Sprintf("⚠ COLLISION (%s)", colDesc) + Reset
				procCol = Dim + "○ FREE" + Reset
			default:
				statusCol = Dim + "○ FREE" + Reset
				procCol = Dim + "—" + Reset
			}
		}

		row := fmt.Sprintf("  %s  %s  %s  %s",
			PadRight(portCol, 8),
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
	} else if portCount == 0 && len(statuses) > 0 {
		fmt.Fprintf(w, "\n  %s✔ Checked %d portless service(s) — none currently running.%s\n", Mint+Bold, len(statuses), Reset)
		fmt.Fprintf(w, "  %s➜ Run 'turn on %s' to boot this workspace.%s\n", Slate, ws.Key, Reset)
	} else if portCount < len(statuses) {
		fmt.Fprintf(w, "\n  %s✔ All %d configured port(s) are clean (%d portless service(s) stopped) and ready to launch!%s\n", Mint+Bold, portCount, len(statuses)-portCount, Reset)
		fmt.Fprintf(w, "  %s➜ Run 'turn on %s' to boot this workspace.%s\n", Slate, ws.Key, Reset)
	} else {
		fmt.Fprintf(w, "\n  %s✔ All %d configured port(s) are clean and ready to launch!%s\n", Mint+Bold, len(statuses), Reset)
		fmt.Fprintf(w, "  %s➜ Run 'turn on %s' to boot this workspace.%s\n", Slate, ws.Key, Reset)
	}

	if collisionCount > 0 && conflictCount == 0 {
		fmt.Fprintf(w, "  %s⚠ Note: %d port(s) collide with other workspace configuration(s). Avoid running them simultaneously.%s\n", Amber, collisionCount, Reset)
	}
	if restrictedCount > 0 {
		fmt.Fprintf(w, "  %s⚠ Note: %d port(s) are marked restricted in ~/.config/turn/settings.yaml. Consider moving via 'turn next-port'.%s\n", Amber, restrictedCount, Reset)
	}
	if duplicateCount > 0 {
		fmt.Fprintf(w, "  %s⚠ Note: %d port(s) are declared by more than one service in this workspace.%s\n", Amber, duplicateCount, Reset)
	}
}

// PrintStop prints the result of stopping services in a workspace.
func PrintStop(w io.Writer, ws *config.Workspace, result port.StopResult) {
	card := NewCard("⏹ Stopping Services: " + ws.Name)
	card.BorderColor = Amber
	card.TitleColor = Amber
	card.Width = 82

	metaLine := fmt.Sprintf("%sWorkspace:%s %s%s%s", Slate, Reset, Amber+Bold, ws.Key, Reset)
	if ws.TotalServices > len(ws.Services) {
		metaLine += fmt.Sprintf("  %s(%d of %d service(s))%s", Dim, len(ws.Services), ws.TotalServices, Reset)
	}
	card.AddLine(metaLine, "")

	if result.Stopped > 0 {
		card.AddLine(
			fmt.Sprintf("%s✔ Stopped %d service process(es).%s", Green+Bold, result.Stopped, Reset),
			fmt.Sprintf("%sOwned services were terminated cleanly.%s", Slate, Reset),
		)
	} else if len(result.Skipped) == 0 {
		card.AddLine(
			fmt.Sprintf("%s○ No active processes found for the selected service(s).%s", Dim, Reset),
			fmt.Sprintf("%sAll targeted services were already stopped.%s", Slate, Reset),
		)
	}

	if len(result.Skipped) > 0 {
		card.AddDivider()
		card.AddLine(fmt.Sprintf("%s⚠ Skipped %d port(s) held by external processes:%s", Amber+Bold, len(result.Skipped), Reset))
		for _, s := range result.Skipped {
			svc := ""
			if len(s.Services) > 0 {
				svc = " [" + s.Services[0] + "]"
			}
			proc := "owner unknown"
			if s.PID > 0 {
				proc = fmt.Sprintf("PID %d (%s)", s.PID, s.ProcessName)
			}
			card.AddLine(fmt.Sprintf("  %s•%s %s:%d%s  %s%s%s%s",
				Rose, Reset, Sky, s.Port, Reset, Dim, proc, svc, Reset))
		}
		card.AddLine("", fmt.Sprintf("%s➜ Use 'turn off %s --force' to terminate them.%s", Slate, ws.Key, Reset))
	}

	card.Render(w)
}
