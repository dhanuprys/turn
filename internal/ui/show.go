package ui

import (
	"fmt"
	"io"
	"os"
	"strings"

	"activator/internal/config"
)

// PrintWorkspaceShow renders an interactive card showing the workspace configuration metadata and raw YAML content.
func PrintWorkspaceShow(w io.Writer, ws *config.Workspace, rawYAML string) {
	card := NewCard(fmt.Sprintf("📄 Workspace Config: %s%s%s", Amber, ws.Key, Cyan))
	card.BorderColor = Cyan
	card.Width = 86

	// Metadata section
	card.AddLine(fmt.Sprintf("%sWorkspace:%s   %s%s%s", Slate, Reset, Amber+Bold, ws.Key, Reset))
	card.AddLine(fmt.Sprintf("%sName:%s        %s%s%s", Slate, Reset, White+Bold, ws.Name, Reset))

	displayPath := ws.ConfigPath
	if home := os.Getenv("HOME"); home != "" && strings.HasPrefix(displayPath, home) {
		displayPath = "~" + strings.TrimPrefix(displayPath, home)
	}
	card.AddLine(fmt.Sprintf("%sConfig File:%s %s%s%s", Slate, Reset, Sky, displayPath, Reset))
	card.AddLine(fmt.Sprintf("%sDirectory:%s   %s%s%s", Slate, Reset, Slate, ws.Directory, Reset))

	var portList []string
	for _, s := range ws.Services {
		if s.Port > 0 {
			portList = append(portList, fmt.Sprintf(":%d", s.Port))
		}
	}
	if len(portList) > 0 {
		card.AddLine(fmt.Sprintf("%sServices:%s    %s%d service(s)%s %s(ports: %s)%s",
			Slate, Reset, White, len(ws.Services), Reset, Sky, strings.Join(portList, ", "), Reset))
	} else {
		card.AddLine(fmt.Sprintf("%sServices:%s    %s%d service(s)%s",
			Slate, Reset, White, len(ws.Services), Reset))
	}

	if len(ws.Docker) > 0 {
		card.AddLine(fmt.Sprintf("%sDocker:%s      %s%s%s", Slate, Reset, Indigo, strings.Join(ws.Docker, ", "), Reset))
	}

	card.AddDivider()

	// YAML content section with styled line numbers
	rawClean := strings.ReplaceAll(rawYAML, "\r\n", "\n")
	lines := strings.Split(strings.TrimRight(rawClean, "\n"), "\n")
	lineNumWidth := len(fmt.Sprintf("%d", len(lines)))
	if lineNumWidth < 2 {
		lineNumWidth = 2
	}

	for i, line := range lines {
		lineNumStr := fmt.Sprintf("%*d", lineNumWidth, i+1)
		if strings.TrimSpace(line) == "" {
			card.AddLine(fmt.Sprintf("%s%s │%s", DarkSlate, lineNumStr, Reset))
		} else {
			styledLine := formatYAMLLine(line)
			card.AddLine(fmt.Sprintf("%s%s │%s %s", DarkSlate, lineNumStr, Reset, styledLine))
		}
	}

	card.Render(w)

	// Quick tips below the card
	fmt.Fprintf(w, "\n")
	fmt.Fprintf(w, "  %s➜ Run 'turn on %s' to boot this stack.%s\n", Slate, ws.Key, Reset)
	fmt.Fprintf(w, "  %s➜ Run 'turn show %s --raw' to pipe pure YAML content.%s\n", Slate, ws.Key, Reset)
	fmt.Fprintf(w, "  %s➜ Run 'turn show %s --path' to output file path.%s\n", Slate, ws.Key, Reset)
}

// formatYAMLLine applies subtle syntax colors to a YAML configuration line.
func formatYAMLLine(line string) string {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "#") {
		return Slate + Dim + line + Reset
	}

	// Check if this is a key: value line
	colonIdx := strings.Index(line, ":")
	if colonIdx != -1 {
		prefix := line[:colonIdx]

		// Extract leading whitespace indentation
		indent := ""
		for _, ch := range prefix {
			if ch == ' ' || ch == '\t' {
				indent += string(ch)
			} else {
				break
			}
		}

		keyPart := prefix[len(indent):]
		var styledKey string
		if strings.HasPrefix(keyPart, "- ") {
			styledKey = indent + "- " + Sky + keyPart[2:] + Reset
		} else {
			styledKey = indent + Sky + keyPart + Reset
		}

		val := line[colonIdx+1:]
		valTrimmed := strings.TrimSpace(val)

		if valTrimmed == "" {
			return styledKey + Cyan + ":" + Reset
		}

		var styledVal string
		if strings.HasPrefix(valTrimmed, "#") {
			styledVal = Slate + Dim + val + Reset
		} else if isNumber(valTrimmed) {
			styledVal = Amber + val + Reset
		} else if valTrimmed == "true" || valTrimmed == "false" {
			styledVal = Mint + val + Reset
		} else {
			styledVal = White + val + Reset
		}

		return styledKey + Cyan + ":" + Reset + styledVal
	}

	// Check for bullet list item without colon (e.g. `  - postgres17`)
	if strings.HasPrefix(trimmed, "- ") {
		dashIdx := strings.Index(line, "- ")
		indent := line[:dashIdx+2]
		item := line[dashIdx+2:]
		return indent + Indigo + item + Reset
	}

	return line
}

func isNumber(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
