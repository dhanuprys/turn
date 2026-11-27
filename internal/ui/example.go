package ui

import (
	"fmt"
	"io"
	"strings"

	"activator/internal/config"
)

// PrintExamplesList formats and prints the catalog of available workspace templates.
func PrintExamplesList(w io.Writer, examples []*config.Example) {
	fmt.Fprintf(w, "%s╔══════════════════════════════════════════════╗%s\n", Cyan, Reset)
	fmt.Fprintf(w, "%s║%s  %s📚 Turn Workspace Examples%s\n", Cyan, Reset, Bold, Reset)
	fmt.Fprintf(w, "%s╚══════════════════════════════════════════════╝%s\n", Cyan, Reset)

	fmt.Fprintf(w, "\n%sAvailable Templates:%s\n", Bold, Reset)
	for _, ex := range examples {
		fmt.Fprintf(w, "  %s• %s%s\n", Green, Bold+ex.Name, Reset)
		if ex.Description != "" {
			fmt.Fprintf(w, "    %s%s%s\n", Cyan, ex.Description, Reset)
		}
		if len(ex.Services) > 0 {
			fmt.Fprintf(w, "    %sServices:%s %s\n", Dim, Reset, strings.Join(ex.Services, ", "))
		}
		if len(ex.Docker) > 0 {
			fmt.Fprintf(w, "    %sDocker:%s   %s\n", Dim, Reset, strings.Join(ex.Docker, ", "))
		}
		fmt.Fprintln(w)
	}

	fmt.Fprintf(w, "%sCommands:%s\n", Dim, Reset)
	fmt.Fprintf(w, "  %sturn example <name>%s             View example YAML configuration\n", Cyan, Reset)
	fmt.Fprintf(w, "  %sturn example <name> --copy%s      Copy to ~/.config/turn/projects/<name>.yaml\n", Cyan, Reset)
	fmt.Fprintf(w, "  %sturn example <name> -c --as <n>%s Copy with a custom workspace name\n", Cyan, Reset)
	fmt.Fprintf(w, "  %sturn example --all%s              Show all example configurations\n", Cyan, Reset)
	fmt.Fprintln(w)
	fmt.Fprintf(w, "%sQuick Start:%s\n", Dim, Reset)
	fmt.Fprintf(w, "  %sturn example fullstack --copy%s\n", Yellow, Reset)
	fmt.Fprintf(w, "  %sturn config%s\n", Yellow, Reset)
	fmt.Fprintf(w, "%s════════════════════════════════════════════════%s\n", Cyan, Reset)
}
