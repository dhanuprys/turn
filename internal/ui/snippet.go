package ui

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"

	"activator/internal/config"
)

const (
	SnippetStartTag = "<!-- turn:start -->"
	SnippetEndTag   = "<!-- turn:end -->"
)

// GenerateSnippet formats a markdown snippet tailored for AGENTS.md, CLAUDE.md, or project docs.
func GenerateSnippet(ws *config.Workspace) string {
	var sb strings.Builder

	sb.WriteString(SnippetStartTag + "\n")
	sb.WriteString("## Workspace & Service Architecture (Turn)\n\n")
	sb.WriteString("This project development environment is orchestrated by **Turn** (`turn`).\n")
	sb.WriteString(fmt.Sprintf("- **Workspace Key**: `%s`\n", ws.Key))
	if ws.Name != "" {
		sb.WriteString(fmt.Sprintf("- **Workspace Name**: %s\n", ws.Name))
	}
	if ws.Directory != "" {
		sb.WriteString(fmt.Sprintf("- **Root Directory**: `%s`\n", ws.Directory))
	}
	sb.WriteString(fmt.Sprintf("- **Boot stack**: `turn on %s` (or `turn on -w %s` for a dedicated window)\n", ws.Key, ws.Key))
	sb.WriteString(fmt.Sprintf("- **Stop stack**: `turn off %s`\n", ws.Key))
	sb.WriteString(fmt.Sprintf("- **Check ports**: `turn check %s`\n", ws.Key))

	if len(ws.Services) > 0 {
		sb.WriteString("\n### Services & Port Allocation\n")
		sb.WriteString("| Service | Working Directory | Command | Port |\n")
		sb.WriteString("|---|---|---|---|\n")

		for _, s := range ws.Services {
			dir := s.Directory
			if dir == "" {
				dir = "."
			}
			portStr := "—"
			if s.Port > 0 {
				portStr = fmt.Sprintf("`:%d`", s.Port)
			}
			sb.WriteString(fmt.Sprintf("| %s | `%s` | `%s` | %s |\n", s.Name, dir, s.Command, portStr))
		}
	}

	if len(ws.Docker) > 0 {
		sb.WriteString("\n### Shared Local Infrastructure (Docker)\n")
		sb.WriteString("This workspace depends on shared containers running on the host (`~/DevSpace/docker/`):\n")
		for _, d := range ws.Docker {
			sb.WriteString(fmt.Sprintf("- `%s`\n", d))
		}
	}

	sb.WriteString("\n### Guidelines for AI Coding Agents:\n")
	sb.WriteString("1. **Port Reservations**: Never alter assigned ports in `.env` or configurations without checking `turn ports`.\n")
	sb.WriteString("2. **Adding New Services**:\n")
	sb.WriteString("   - Allocate clean ports from the safe band (`20000-29999`):\n")
	sb.WriteString("     ```bash\n")
	sb.WriteString("     turn next-port          # Single port\n")
	sb.WriteString("     turn next-port -c -n 2  # Consecutive ports (e.g. backend + frontend)\n")
	sb.WriteString("     ```\n")
	sb.WriteString(fmt.Sprintf("   - Update `~/.config/turn/projects/%s.yaml` with the new service details.\n", ws.Key))
	sb.WriteString(fmt.Sprintf("   - Refresh this section using: `turn snippet %s -w`\n", ws.Key))
	sb.WriteString(fmt.Sprintf("3. **Pre-flight & Health Checks**: Run `turn check %s` or `turn ports` to inspect active listeners before testing endpoints or debugging startup failures.\n", ws.Key))
	sb.WriteString(SnippetEndTag + "\n")

	return sb.String()
}

// WriteOrUpdateSnippetFile writes the snippet to a target file (e.g. AGENTS.md).
// If the file already contains <!-- turn:start --> ... <!-- turn:end -->, it cleanly replaces that block.
// Otherwise, it appends the snippet to the end of the file.
func WriteOrUpdateSnippetFile(filePath string, snippet string) error {
	content, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return os.WriteFile(filePath, []byte(snippet), 0644)
		}
		return err
	}

	fileStr := string(content)
	rePattern := regexp.MustCompile(`(?s)<!-- turn:start -->.*?<!-- turn:end -->\n?`)

	if rePattern.MatchString(fileStr) {
		newContent := rePattern.ReplaceAllString(fileStr, snippet)
		return os.WriteFile(filePath, []byte(newContent), 0644)
	}

	// Append
	if !strings.HasSuffix(fileStr, "\n") {
		fileStr += "\n"
	}
	fileStr += "\n" + snippet
	return os.WriteFile(filePath, []byte(fileStr), 0644)
}

// CopyToClipboard copies the given text to the macOS clipboard using pbcopy.
func CopyToClipboard(text string) error {
	cmd := exec.Command("pbcopy")
	cmd.Stdin = bytes.NewReader([]byte(text))
	return cmd.Run()
}
