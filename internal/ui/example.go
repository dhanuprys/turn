package ui

import (
	"fmt"
	"io"
	"strings"

	"activator/internal/config"
)

// PrintExamplesList formats and prints the catalog of available workspace templates.
func PrintExamplesList(w io.Writer, examples []*config.Example) {
	card := NewCard("📚 Turn Workspace Examples")
	card.Width = 86

	for i, ex := range examples {
		card.AddLine(fmt.Sprintf("%s📦 %s%s", Green+Bold, ex.Name, Reset))
		if ex.Description != "" {
			card.AddLine(fmt.Sprintf("   %s%s%s", Sky, ex.Description, Reset))
		}
		if len(ex.Services) > 0 {
			card.AddLine(fmt.Sprintf("   %sServices:%s %s", Slate, Reset, strings.Join(ex.Services, ", ")))
		}
		if len(ex.Docker) > 0 {
			card.AddLine(fmt.Sprintf("   %sDocker:%s   %s", Slate, Reset, strings.Join(ex.Docker, ", ")))
		}

		if i < len(examples)-1 {
			card.AddLine("")
		}
	}

	card.Render(w)

	fmt.Fprintln(w)
	fmt.Fprintf(w, "%sQUICK START%s\n", Bold+Violet, Reset)
	fmt.Fprintf(w, "  %sturn example fullstack --copy%s        Copy template to ~/.config/turn/projects/\n", Cyan, Reset)
	fmt.Fprintf(w, "  %sturn example fullstack -c --as myapp%s Copy with custom workspace name\n", Cyan, Reset)
	fmt.Fprintf(w, "  %sturn example <name>%s                  Inspect template YAML configuration\n", Cyan, Reset)
	fmt.Fprintf(w, "  %sturn example --all%s                  Display all starter configurations\n", Cyan, Reset)
}
