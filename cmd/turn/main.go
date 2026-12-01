package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"activator/internal/config"
	"activator/internal/launcher"
	"activator/internal/port"
	"activator/internal/ui"
	"activator/internal/uninstaller"
	"activator/internal/updater"

	"github.com/urfave/cli/v2"
)

func resolveConfigDirs(customDir string) []string {
	if customDir != "" {
		return []string{config.ExpandPath(customDir)}
	}

	// Migrate legacy ~/.config/turn/*.yaml to ~/.config/turn/projects/ if needed
	config.MigrateLegacyConfigs()

	var dirs []string
	seen := make(map[string]bool)

	addDir := func(d string) {
		expanded := config.ExpandPath(d)
		if expanded == "" || seen[expanded] {
			return
		}
		if info, err := os.Stat(expanded); err == nil && info.IsDir() {
			seen[expanded] = true
			dirs = append(dirs, expanded)
		}
	}

	// 1. User config directory ~/.config/turn/projects (canonical)
	addDir("~/.config/turn/projects")

	// 2. Environment variable overrides
	if env := os.Getenv("TURN_CONFIG_DIR"); env != "" {
		addDir(env)
	}
	if env := os.Getenv("ACTIVATOR_CONFIG_DIR"); env != "" {
		addDir(env)
	}

	// 4. Current working directory ./configs
	addDir("configs")

	// 5. Relative to executable
	if exePath, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exePath)
		addDir(filepath.Join(exeDir, "configs"))
		addDir(filepath.Join(exeDir, "..", "configs"))
	}

	// If no directories exist yet, fallback to ~/.config/turn/projects
	if len(dirs) == 0 {
		dirs = append(dirs, config.ExpandPath("~/.config/turn/projects"))
	}

	return dirs
}

func getFlagBool(c *cli.Context, names ...string) bool {
	for _, name := range names {
		if c.Bool(name) {
			return true
		}
		for _, ctx := range c.Lineage() {
			if ctx.Bool(name) {
				return true
			}
		}
		for _, arg := range c.Args().Slice() {
			if arg == "--"+name || arg == "-"+name {
				return true
			}
		}
	}
	return false
}

func getFirstTarget(c *cli.Context) string {
	args := c.Args().Slice()
	for i, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			if arg == "on" || arg == "boot" || arg == "start" || arg == "up" {
				for j := i + 1; j < len(args); j++ {
					if !strings.HasPrefix(args[j], "-") {
						return args[j]
					}
				}
				return ""
			}
			return arg
		}
	}
	return ""
}

func getConfigDirs(c *cli.Context) []string {
	dir := c.String("config-dir")
	if dir == "" {
		for _, ctx := range c.Lineage() {
			if d := ctx.String("config-dir"); d != "" {
				dir = d
				break
			}
		}
	}
	if dir == "" {
		for i := 0; i < len(os.Args); i++ {
			arg := os.Args[i]
			if arg == "--config-dir" && i+1 < len(os.Args) {
				dir = os.Args[i+1]
				break
			} else if strings.HasPrefix(arg, "--config-dir=") {
				dir = strings.TrimPrefix(arg, "--config-dir=")
				break
			}
		}
	}
	return resolveConfigDirs(dir)
}

func runOn(c *cli.Context, configDirs []string, target string) error {
	if target == "" {
		return fmt.Errorf("no workspace specified. Usage: turn on <workspace>\nRun 'turn list' to see available workspaces")
	}

	ws, err := config.FindWorkspace(target, configDirs...)
	if err != nil {
		return err
	}

	newWindow := getFlagBool(c, "new-window", "w")
	dryRun := getFlagBool(c, "dry-run")
	allWorkspaces, _ := config.FindConfigs(configDirs...)

	if err := launcher.Launch(ws, allWorkspaces, newWindow, dryRun); err != nil {
		return err
	}

	// Output workspace target directory to stdout for shell wrapper redirection
	if !dryRun && ws.Directory != "" {
		fmt.Println(ws.Directory)
	}

	return nil
}

func runOff(c *cli.Context, configDirs []string, target string) error {
	if target == "" {
		return fmt.Errorf("no workspace specified. Usage: turn off <workspace>\nRun 'turn list' to see available workspaces")
	}

	ws, err := config.FindWorkspace(target, configDirs...)
	if err != nil {
		return err
	}

	force := getFlagBool(c, "force", "f")
	result, err := port.StopWorkspace(ws, force)
	if err != nil {
		return err
	}

	ui.PrintStop(os.Stderr, ws, result)
	return nil
}

func runPorts(c *cli.Context, configDirs []string) error {
	workspaces, err := config.FindConfigs(configDirs...)
	if err != nil {
		return err
	}
	if len(workspaces) == 0 {
		return fmt.Errorf("no workspace configs found in %v", configDirs)
	}

	statuses, conflicts := port.ScanAll(workspaces)
	showOnlyConflicts := c.Bool("conflicts")
	if showOnlyConflicts {
		// Filter statuses to only those with cross-workspace conflicts
		var filtered []port.PortStatus
		for _, s := range statuses {
			if len(s.Workspaces) > 1 || s.Duplicate {
				filtered = append(filtered, s)
			}
		}
		ui.PrintPortsTable(os.Stderr, filtered, conflicts, len(workspaces))
	} else {
		ui.PrintPortsTable(os.Stderr, statuses, conflicts, len(workspaces))
	}
	return nil
}

func runCheck(c *cli.Context, configDirs []string, target string) error {
	if target == "" {
		return fmt.Errorf("no workspace specified. Usage: turn check <workspace>\nRun 'turn list' to see available workspaces")
	}

	ws, err := config.FindWorkspace(target, configDirs...)
	if err != nil {
		return err
	}

	allWorkspaces, _ := config.FindConfigs(configDirs...)
	statuses := port.ScanWorkspace(ws, allWorkspaces...)
	ui.PrintCheck(os.Stderr, ws, statuses)
	return nil
}

func runList(c *cli.Context, configDirs []string) error {
	workspaces, err := config.FindConfigs(configDirs...)
	if err != nil {
		return err
	}

	if c.Bool("raw") {
		for _, ws := range workspaces {
			fmt.Println(ws.Key)
		}
		return nil
	}

	ui.PrintList(os.Stdout, workspaces)
	return nil
}

func runShow(c *cli.Context, configDirs []string, target string) error {
	rawFlag := c.Bool("raw")
	pathFlag := c.Bool("path")
	jsonFlag := c.Bool("json")

	// Parse arguments flexibly so flags can follow positional target (e.g. `turn show momenu --raw`)
	args := c.Args().Slice()
	for _, arg := range args {
		switch arg {
		case "-r", "--raw":
			rawFlag = true
		case "-p", "--path":
			pathFlag = true
		case "--json":
			jsonFlag = true
		default:
			if !strings.HasPrefix(arg, "-") && target == "" {
				target = arg
			}
		}
	}

	if target == "" {
		return fmt.Errorf("no workspace specified. Usage: turn show <workspace> [--raw|--path|--json]\nRun 'turn list' to see available workspaces")
	}

	ws, err := config.FindWorkspace(target, configDirs...)
	if err != nil {
		return err
	}

	rawBytes, err := os.ReadFile(ws.ConfigPath)
	if err != nil {
		return fmt.Errorf("failed to read config file at %s: %w", ws.ConfigPath, err)
	}
	rawYAML := string(rawBytes)

	// Flag 1: Print file path only
	if pathFlag {
		fmt.Println(ws.ConfigPath)
		return nil
	}

	// Flag 2: Print pure raw YAML only
	if rawFlag {
		fmt.Print(rawYAML)
		return nil
	}

	// Flag 3: Print parsed JSON
	if jsonFlag {
		data, err := json.MarshalIndent(ws, "", "  ")
		if err != nil {
			return fmt.Errorf("failed to marshal workspace to json: %w", err)
		}
		fmt.Println(string(data))
		return nil
	}

	// Default behavior:
	// If stdout is not a TTY (piped or redirected), output pure raw YAML directly
	if !ui.IsTerminal(os.Stdout) {
		fmt.Print(rawYAML)
		return nil
	}

	// Interactive TTY: Print formatted card
	ui.PrintWorkspaceShow(os.Stdout, ws, rawYAML)
	return nil
}

func runNextPort(c *cli.Context, configDirs []string) error {
	settings, err := config.LoadSettings(configDirs...)
	if err != nil {
		return err
	}

	workspaces, _ := config.FindConfigs(configDirs...)

	minPort, maxPort, err := settings.GetPortRange()
	if err != nil {
		return err
	}

	if customRange := c.String("range"); customRange != "" {
		minPort, maxPort, err = config.ParsePortRange(customRange)
		if err != nil {
			return err
		}
	}

	count := c.Int("count")
	if count <= 0 {
		count = 1
	}

	opts := port.AllocatorOptions{
		Count:       count,
		Consecutive: c.Bool("consecutive"),
		StartPort:   c.Int("start"),
		MinPort:     minPort,
		MaxPort:     maxPort,
		Blacklist:   settings.GetReservedPorts(),
		Workspaces:  workspaces,
	}

	ports, err := port.FindNextPorts(opts)
	if err != nil {
		return err
	}

	if c.Bool("json") {
		return json.NewEncoder(os.Stdout).Encode(ports)
	}

	if ui.IsTerminal(os.Stdout) && !c.Bool("quiet") {
		card := ui.NewCard("🎯 Safe Port Allocation")
		card.Width = 76
		card.BorderColor = ui.Mint
		card.TitleColor = ui.Mint + ui.Bold

		portSummary := fmt.Sprintf(":%d", ports[0])
		if len(ports) > 1 {
			portSummary = fmt.Sprintf(":%d – :%d (%d ports)", ports[0], ports[len(ports)-1], len(ports))
		}
		card.AddLine(
			fmt.Sprintf("%sAllocated Port:%s   %s%s%s", ui.Slate, ui.Reset, ui.Mint+ui.Bold, portSummary, ui.Reset),
			fmt.Sprintf("%sSafe Range:%s       %d – %d", ui.Slate, ui.Reset, minPort, maxPort),
			fmt.Sprintf("%sSocket Probing:%s   %s✔ Verified clean across IPv4 & IPv6 loopback%s", ui.Slate, ui.Reset, ui.Green, ui.Reset),
			fmt.Sprintf("%sConfigs Scanned:%s  %s✔ 0 collisions across %d registered workspace(s)%s", ui.Slate, ui.Reset, ui.Green, len(workspaces), ui.Reset),
		)
		card.Render(os.Stderr)
		fmt.Fprintln(os.Stderr)
	}

	for _, p := range ports {
		fmt.Println(p)
	}
	return nil
}

func runSnippet(c *cli.Context, configDirs []string, target string) error {
	if strings.HasPrefix(target, "-") {
		target = ""
	}

	writeToFile := c.Bool("write") || c.String("file") != ""
	targetFile := c.String("file")
	copyClipboard := c.Bool("clipboard")
	forceStdout := c.Bool("stdout")

	// Parse arguments flexibly so flags can follow positional target (e.g. `turn snippet <ws> -w`)
	args := c.Args().Slice()
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-w" || arg == "--write":
			writeToFile = true
		case arg == "-c" || arg == "--clipboard":
			copyClipboard = true
		case arg == "--stdout":
			forceStdout = true
		case arg == "-f" || arg == "--file":
			if i+1 < len(args) {
				targetFile = args[i+1]
				writeToFile = true
				i++
			}
		case strings.HasPrefix(arg, "-f="):
			targetFile = strings.TrimPrefix(arg, "-f=")
			writeToFile = true
		case strings.HasPrefix(arg, "--file="):
			targetFile = strings.TrimPrefix(arg, "--file=")
			writeToFile = true
		case !strings.HasPrefix(arg, "-"):
			if target == "" {
				target = arg
			}
		}
	}

	if target == "" {
		return fmt.Errorf("no workspace specified. Usage: turn snippet <workspace>\nRun 'turn list' to see available workspaces")
	}

	ws, err := config.FindWorkspace(target, configDirs...)
	if err != nil {
		return err
	}

	snippet := ui.GenerateSnippet(ws)

	if writeToFile {
		if targetFile == "" {
			targetFile = "AGENTS.md"
		}
		if err := ui.WriteOrUpdateSnippetFile(targetFile, snippet); err != nil {
			return fmt.Errorf("failed to write snippet to %s: %w", targetFile, err)
		}

		card := ui.NewCard("🤖 AI Agent Context Generator")
		card.Width = 76
		card.TitleColor = ui.Violet + ui.Bold
		card.BorderColor = ui.Violet
		card.AddLine(
			fmt.Sprintf("%sWorkspace:%s   %s%s%s", ui.Slate, ui.Reset, ui.Amber+ui.Bold, ws.Name+" ("+ws.Key+")", ui.Reset),
			fmt.Sprintf("%sTarget File:%s %s%s%s", ui.Slate, ui.Reset, ui.Green, targetFile, ui.Reset),
			fmt.Sprintf("%sServices:%s    %d services documented", ui.Slate, ui.Reset, len(ws.Services)),
			fmt.Sprintf("%sDirectives:%s  Port allocation guidelines & safe range (20000-29999)", ui.Slate, ui.Reset),
		)
		card.Render(os.Stderr)
		fmt.Fprintf(os.Stderr, "\n  %s✔ Successfully synchronized AI context in %s!%s\n", ui.Mint+ui.Bold, targetFile, ui.Reset)
	}

	if copyClipboard {
		if err := ui.CopyToClipboard(snippet); err != nil {
			fmt.Fprintf(os.Stderr, "%s✖ Failed to copy to clipboard: %v%s\n", ui.Red, err, ui.Reset)
		} else {
			card := ui.NewCard("🤖 AI Agent Context Generator")
			card.Width = 76
			card.TitleColor = ui.Violet + ui.Bold
			card.BorderColor = ui.Violet
			card.AddLine(
				fmt.Sprintf("%sWorkspace:%s   %s%s%s", ui.Slate, ui.Reset, ui.Amber+ui.Bold, ws.Name+" ("+ws.Key+")", ui.Reset),
				fmt.Sprintf("%sDestination:%s %smacOS System Clipboard (pbcopy)%s", ui.Slate, ui.Reset, ui.Green, ui.Reset),
				fmt.Sprintf("%sServices:%s    %d services documented", ui.Slate, ui.Reset, len(ws.Services)),
			)
			card.Render(os.Stderr)
			fmt.Fprintf(os.Stderr, "\n  %s✔ Copied snippet for %s to clipboard! Ready to paste into agent chat.%s\n", ui.Mint+ui.Bold, ws.Key, ui.Reset)
		}
	}

	if (!writeToFile && !copyClipboard) || forceStdout {
		fmt.Print(snippet)
	}

	return nil
}

func runExample(c *cli.Context) error {
	var exampleDirs []string
	if dir := c.String("config-dir"); dir != "" {
		if filepath.Base(dir) == "examples" {
			exampleDirs = append(exampleDirs, dir)
		} else {
			exampleDirs = append(exampleDirs, filepath.Join(dir, "examples"))
		}
	}

	copyFlag := c.Bool("copy")
	asName := c.String("as")
	forceFlag := c.Bool("force")
	allFlag := c.Bool("all")
	listFlag := c.Bool("list")
	target := c.Args().First()

	// Parse arguments flexibly so flags can follow positional target (e.g. `turn example fullstack --copy`)
	args := c.Args().Slice()
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-c" || arg == "--copy":
			copyFlag = true
		case arg == "-f" || arg == "--force":
			forceFlag = true
		case arg == "-l" || arg == "--list":
			listFlag = true
		case arg == "--all":
			allFlag = true
		case arg == "-a" || arg == "--as":
			if i+1 < len(args) {
				asName = args[i+1]
				copyFlag = true
				i++
			}
		case strings.HasPrefix(arg, "-a="):
			asName = strings.TrimPrefix(arg, "-a=")
			copyFlag = true
		case strings.HasPrefix(arg, "--as="):
			asName = strings.TrimPrefix(arg, "--as=")
			copyFlag = true
		case !strings.HasPrefix(arg, "-"):
			if target == "" {
				target = arg
			}
		}
	}

	if allFlag {
		examples, err := config.GetExamples(exampleDirs...)
		if err != nil {
			return err
		}
		for i, ex := range examples {
			if i > 0 {
				fmt.Println("\n" + strings.Repeat("-", 60) + "\n")
			}
			fmt.Fprintf(os.Stderr, "%s# Example: %s (%s)%s\n", ui.Cyan, ex.Name, ex.Title, ui.Reset)
			fmt.Print(ex.Content)
		}
		return nil
	}

	if target == "" || listFlag {
		examples, err := config.GetExamples(exampleDirs...)
		if err != nil {
			return err
		}
		ui.PrintExamplesList(os.Stdout, examples)
		return nil
	}

	// Specific example requested
	if copyFlag {
		destPath, err := config.CopyExample(target, "", asName, forceFlag, exampleDirs...)
		if err != nil {
			return err
		}
		name := asName
		if name == "" {
			name = target
		}
		fmt.Fprintf(os.Stderr, "  %s✔ Copied example template %q to %s%s\n", ui.Green, target, destPath, ui.Reset)
		fmt.Fprintf(os.Stderr, "  %s► Run 'turn config' to customize or 'turn on %s' to launch.%s\n", ui.Cyan, name, ui.Reset)
		return nil
	}

	ex, err := config.GetExample(target, exampleDirs...)
	if err != nil {
		return err
	}

	fmt.Print(ex.Content)
	return nil
}

func runConfig() error {
	editor := os.Getenv("EDITOR")
	if editor == "" {
		if _, err := exec.LookPath("agy-ide"); err == nil {
			editor = "agy-ide"
		} else if _, err := exec.LookPath("code"); err == nil {
			editor = "code"
		} else {
			editor = "open"
		}
	}
	userDir := config.ExpandPath("~/.config/turn")
	projectsDir := filepath.Join(userDir, "projects")
	if err := os.MkdirAll(projectsDir, 0755); err != nil {
		return fmt.Errorf("failed to create projects directory %s: %w", projectsDir, err)
	}
	fmt.Fprintf(os.Stderr, "  %s► Opening %s with %s...%s\n", ui.Cyan, userDir, editor, ui.Reset)
	cmd := exec.Command(editor, userDir)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func runUpdate(c *cli.Context, configDirs []string) error {
	if c.Bool("background") {
		settings, _ := config.LoadSettings(configDirs...)
		return updater.BackgroundCheck(settings)
	}

	if c.Bool("check") {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		fmt.Fprintf(os.Stderr, "  %s► Checking for Turn updates...%s\n", ui.Cyan, ui.Reset)
		repoDir := updater.ResolveRepoDir()
		status, err := updater.CheckUpdate(ctx, repoDir)
		if err != nil {
			return fmt.Errorf("failed to check for updates: %w", err)
		}

		if status.UpToDate {
			fmt.Fprintf(os.Stderr, "  %s✔ Turn is up to date (%s).%s\n", ui.Green, status.Current, ui.Reset)
		} else {
			fmt.Fprintf(os.Stderr, "  %s💡 A new version is available! (%s → %s)%s\n", ui.Yellow, status.Current, status.Latest, ui.Reset)
			fmt.Fprintf(os.Stderr, "  %sRun 'turn update' to upgrade.%s\n", ui.Cyan, ui.Reset)
		}
		return nil
	}

	force := c.Bool("force")
	return updater.ApplyUpdate(force)
}

func runInit() error {
	exeDir := ""
	if turnHome := os.Getenv("TURN_HOME"); turnHome != "" {
		exeDir = filepath.Join(config.ExpandPath(turnHome), "bin")
	} else if exePath, err := os.Executable(); err == nil {
		exeDir = filepath.Dir(exePath)
	} else {
		home, _ := os.UserHomeDir()
		exeDir = filepath.Join(home, ".turn", "bin")
	}

	safeExeDir := "'" + strings.ReplaceAll(exeDir, "'", `'\''`) + "'"

	script := fmt.Sprintf(`# Turn — macOS Terminal Workspace Launcher & Port Manager
# https://github.com/dhanuprys/turn

export PATH=%s:"$PATH"

# Non-blocking background update notification & check
if [ -f "$HOME/.config/turn/.update_available" ]; then
    printf "\033[1;33m💡 A new version of Turn is available!\033[0m Run \033[0;36mturn update\033[0m to upgrade.\n" >&2
fi
(command turn update --background >/dev/null 2>&1 &)

turn() {
    local cmd="$1"
    if [ "$cmd" = "on" ] || [ "$cmd" = "boot" ] || [ "$cmd" = "start" ] || [ "$cmd" = "up" ]; then
        shift
        local target_dir
        target_dir="$(command turn on "$@")"
        local ret=$?
        if [ $ret -eq 0 ] && [ -n "$target_dir" ] && [ -d "$target_dir" ]; then
            cd "$target_dir"
        fi
        return $ret
    fi

    case "$cmd" in
        off|stop|down)
            shift
            command turn off "$@"
            ;;
        ports|-p|--ports|status|list|-l|--list|ls|check|-c|--check|show|inspect|cat|info|view|next-port|free-port|allocate|snippet|prompt|example|examples|config|init|update|upgrade|uninstall|help|-h|--help|-v|--version|version)
            command turn "$@"
            ;;
        "")
            command turn --help
            ;;
        *)
            local target_dir
            target_dir="$(command turn on "$@")"
            local ret=$?
            if [ $ret -eq 0 ] && [ -n "$target_dir" ] && [ -d "$target_dir" ]; then
                cd "$target_dir"
            fi
            return $ret
            ;;
    esac
}

# Backward compatibility aliases
boot() {
    case "$1" in
        -l|--list|list|ls)
            turn list "${@:2}"
            ;;
        -p|--ports|ports|status)
            turn ports "${@:2}"
            ;;
        -c|--check|check)
            shift
            turn check "$@"
            ;;
        show|inspect|cat|info|view)
            turn "$@"
            ;;
        -s|--stop|stop|off|down)
            shift
            turn off "$@"
            ;;
        -h|--help|help)
            turn --help
            ;;
        *)
            turn on "$@"
            ;;
    esac
}

boot-config() {
    turn config "$@"
}

# Zsh auto-completion
if [ -n "$ZSH_VERSION" ]; then
    _turn_completion() {
        local -a workspaces subcommands
        workspaces=(${(f)"$(turn list --raw 2>/dev/null)"})

        subcommands=(
            'on:Boot workspace services in Terminal tabs and cd to root'
            'off:Gracefully stop active processes on workspace ports'
            'ports:Display global port allocation map and detect collisions'
            'status:Display global port allocation map and detect collisions'
            'check:Audit port availability and conflicts for a workspace'
            'show:Inspect raw configuration, file path, or JSON for a workspace'
            'inspect:Inspect raw configuration, file path, or JSON for a workspace'
            'list:List all available workspace configurations'
            'next-port:Allocate clean, conflict-free ports from safe band (20000-29999)'
            'snippet:Inject or generate architecture snippet for AI coding agents'
            'prompt:Inject or generate architecture snippet for AI coding agents'
            'example:Inspect, list, or copy starter workspace templates'
            'examples:Inspect, list, or copy starter workspace templates'
            'config:Open ~/.config/turn in editor or IDE'
            'update:Update Turn to latest release from GitHub'
            'uninstall:Uninstall Turn, clean shell profiles, and remove binaries'
            '-w:Open in dedicated new Terminal window'
            '--new-window:Open in dedicated new Terminal window'
            '--dry-run:Preview AppleScript commands without executing'
            '-h:Display help'
            '--help:Display help'
        )

        _arguments -s \
            '1:subcommand or workspace:->args' \
            '2:workspace:->workspaces' && return 0

        case "$state" in
            args)
                _describe -t subcommands 'commands' subcommands
                _describe -t workspaces 'available workspaces' workspaces
                ;;
            workspaces)
                _describe -t workspaces 'available workspaces' workspaces
                ;;
        esac
    }

    if (( $+functions[compdef] )); then
        compdef _turn_completion turn boot activator 2>/dev/null || true
    fi
fi

# Bash auto-completion
if [ -n "$BASH_VERSION" ]; then
    _turn_bash_completion() {
        local cur prev
        cur="${COMP_WORDS[COMP_CWORD]}"
        prev="${COMP_WORDS[COMP_CWORD-1]}"
        local subcommands="on off ports status check show inspect list next-port snippet prompt example examples config update uninstall init --help --new-window -w --dry-run"
        if [ "$COMP_CWORD" -eq 1 ]; then
            local workspaces
            workspaces="$(turn list --raw 2>/dev/null)"
            COMPREPLY=($(compgen -W "${subcommands} ${workspaces}" -- "$cur"))
        elif [ "$COMP_CWORD" -eq 2 ]; then
            case "$prev" in
                on|off|check|show|inspect|cat|info|view|snippet|prompt)
                    local workspaces
                    workspaces="$(turn list --raw 2>/dev/null)"
                    COMPREPLY=($(compgen -W "${workspaces}" -- "$cur"))
                    ;;
                example|examples)
                    COMPREPLY=($(compgen -W "fullstack microservices" -- "$cur"))
                    ;;
            esac
        fi
    }
    complete -F _turn_bash_completion turn boot activator 2>/dev/null || true
fi
`, safeExeDir)

	fmt.Print(script)
	return nil
}

func main() {
	cli.AppHelpTemplate = fmt.Sprintf(`%s╭─ ⚡ Turn — macOS Terminal Workspace Engine (v{{.Version}}) ───────────────────────╮
│  {{.Usage}}                                                           │
╰────────────────────────────────────────────────────────────────────────╯%s

%sUSAGE%s
  turn on <workspace> [flags]        Boot workspace in Terminal tabs
  turn off <workspace>               Gracefully stop services
  turn <command> [arguments...]

%sCORE COMMANDS%s
  %son, boot%s            Boot workspace services and redirect shell
  %soff, stop%s           Gracefully terminate services on workspace ports
  %scheck, -c%s           Audit port availability and detect conflicts
  %sshow, inspect%s       Inspect workspace configuration, YAML, or path
  %slist, ls%s            List all registered workspace profiles
  %sports, status%s       Display global port allocation & conflict matrix
  %snext-port%s           Allocate clean, conflict-free port (20000-29999)
  %ssnippet%s             Generate AI coding agent architecture snippet
  %sexample%s             Inspect or copy workspace starter templates
  %sconfig%s              Open ~/.config/turn in your editor
  %supdate%s              Update Turn to the latest version
  %sinit%s                Emit shell integration for ~/.zshrc or ~/.bashrc
  %suninstall%s           Uninstall Turn and clean shell integration

%sGLOBAL FLAGS%s
  -w, --new-window        Launch tabs in a dedicated new Terminal window
  --dry-run               Preview AppleScript commands without launching
  --config-dir <dir>      Override workspace configuration directory
  -v, --version           Print Turn version
  -h, --help              Show help information

%sDOCUMENTATION & SOURCE%s
  https://github.com/dhanuprys/turn
`, ui.Cyan, ui.Reset, ui.Bold+ui.Violet, ui.Reset, ui.Bold+ui.Violet, ui.Reset,
		ui.Green+ui.Bold, ui.Reset,
		ui.Amber+ui.Bold, ui.Reset,
		ui.Sky+ui.Bold, ui.Reset,
		ui.Violet+ui.Bold, ui.Reset,
		ui.Mint+ui.Bold, ui.Reset,
		ui.Cyan+ui.Bold, ui.Reset,
		ui.Violet+ui.Bold, ui.Reset,
		ui.Sky+ui.Bold, ui.Reset,
		ui.Mint+ui.Bold, ui.Reset,
		ui.Amber+ui.Bold, ui.Reset,
		ui.Green+ui.Bold, ui.Reset,
		ui.Cyan+ui.Bold, ui.Reset,
		ui.Rose+ui.Bold, ui.Reset,
		ui.Bold+ui.Violet, ui.Reset,
		ui.Bold+ui.Violet, ui.Reset,
	)

	app := &cli.App{
		Name:    "turn",
		Version: "1.0.0",
		Usage:   "High-performance macOS workspace launcher, development orchestrator & port manager",
		Description: "Turn orchestrates multi-service local development stacks across tabbed macOS Terminal sessions,\n" +
			"audits network ports concurrently, prevents address collisions, and provides deterministic\n" +
			"project context to AI coding agents (OpenCode, Claude Code, Cursor, Copilot).",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "config-dir",
				Usage:   "Directory containing workspace YAML configs (default: ~/.config/turn/projects)",
				EnvVars: []string{"TURN_CONFIG_DIR", "ACTIVATOR_CONFIG_DIR"},
			},
			&cli.BoolFlag{
				Name:    "new-window",
				Aliases: []string{"w"},
				Usage:   "Launch workspace services in a dedicated new macOS Terminal window",
			},
			&cli.BoolFlag{
				Name:  "dry-run",
				Usage: "Preview generated AppleScript commands and paths without executing",
			},
			&cli.BoolFlag{
				Name:    "list",
				Aliases: []string{"l"},
				Usage:   "List all registered workspaces (pass --raw for machine-readable keys)",
			},
			&cli.BoolFlag{
				Name:    "ports",
				Aliases: []string{"p"},
				Usage:   "Display global port allocation map, active listeners, and multi-workspace collisions",
			},
			&cli.StringFlag{
				Name:    "check",
				Aliases: []string{"c"},
				Usage:   "Check port availability and identify process conflicts for a workspace",
			},
			&cli.StringFlag{
				Name:    "stop",
				Aliases: []string{"s"},
				Usage:   "Gracefully terminate running services listening on workspace ports",
			},
		},
		Commands: []*cli.Command{
			{
				Name:      "on",
				Aliases:   []string{"boot", "start", "up"},
				Usage:     "Boot workspace services in macOS Terminal tabs and cd shell to project root",
				ArgsUsage: "<workspace>",
				Description: "Loads the workspace profile from ~/.config/turn/projects/<workspace>.yaml, checks for port conflicts,\n" +
					"and spawns each service in a dedicated Terminal.app tab in a single fast AppleScript batch.",
				Flags: []cli.Flag{
					&cli.BoolFlag{
						Name:    "new-window",
						Aliases: []string{"w"},
						Usage:   "Launch tabs in a dedicated new Terminal window",
					},
					&cli.BoolFlag{
						Name:  "dry-run",
						Usage: "Preview generated AppleScript without launching Terminal tabs",
					},
				},
				Action: func(c *cli.Context) error {
					return runOn(c, getConfigDirs(c), getFirstTarget(c))
				},
			},
			{
				Name:      "off",
				Aliases:   []string{"stop", "down"},
				Usage:     "Gracefully terminate all running services listening on workspace ports",
				ArgsUsage: "<workspace>",
				Description: "Finds all active process listeners bound to ports declared in the workspace configuration\n" +
					"and sends SIGTERM (with SIGKILL escalation). Foreign processes are skipped unless --force is given.",
				Flags: []cli.Flag{
					&cli.BoolFlag{
						Name:    "force",
						Aliases: []string{"f"},
						Usage:   "Force terminate foreign processes occupying declared workspace ports",
					},
				},
				Action: func(c *cli.Context) error {
					return runOff(c, getConfigDirs(c), getFirstTarget(c))
				},
			},
			{
				Name:    "ports",
				Aliases: []string{"status", "-p", "--ports"},
				Usage:   "Display global port allocation map, active listeners, and detect cross-workspace collisions",
				Description: "Concurrently scans every port configured across all workspace YAML files using TCP loopback probes\n" +
					"(~15ms total scan time) and identifies listening PIDs and command names.",
				Flags: []cli.Flag{
					&cli.BoolFlag{
						Name:    "conflicts",
						Aliases: []string{"c"},
						Usage:   "Show only ports that are in conflict (declared by multiple workspaces)",
					},
				},
				Action: func(c *cli.Context) error {
					return runPorts(c, getConfigDirs(c))
				},
			},
			{
				Name:        "check",
				Aliases:     []string{"-c", "--check"},
				Usage:       "Audit port availability and detect process conflicts for a specific workspace",
				ArgsUsage:   "<workspace>",
				Description: "Verifies whether each service port in the target workspace is free or already bound by an active process.",
				Action: func(c *cli.Context) error {
					return runCheck(c, getConfigDirs(c), getFirstTarget(c))
				},
			},
			{
				Name:      "show",
				Aliases:   []string{"inspect", "info", "cat", "view"},
				Usage:     "Inspect raw YAML configuration, file path, or JSON for a workspace",
				ArgsUsage: "<workspace>",
				Description: "Displays the workspace's YAML configuration with syntax styling and metadata,\n" +
					"or outputs raw YAML / JSON / file path for scripting and piping.",
				Flags: []cli.Flag{
					&cli.BoolFlag{
						Name:    "raw",
						Aliases: []string{"r"},
						Usage:   "Print pure raw YAML content without borders or colors (ideal for piping)",
					},
					&cli.BoolFlag{
						Name:    "path",
						Aliases: []string{"p"},
						Usage:   "Print only the absolute file path to the workspace YAML file",
					},
					&cli.BoolFlag{
						Name:  "json",
						Usage: "Output parsed workspace model as formatted JSON",
					},
				},
				Action: func(c *cli.Context) error {
					return runShow(c, getConfigDirs(c), getFirstTarget(c))
				},
			},
			{
				Name:        "list",
				Aliases:     []string{"ls", "-l", "--list"},
				Usage:       "List all available workspace configurations",
				Description: "Scans ~/.config/turn/projects and displays registered workspace keys with usage hints.",
				Flags: []cli.Flag{
					&cli.BoolFlag{
						Name:  "raw",
						Usage: "Print only workspace keys (one per line) for shell scripting or piping",
					},
				},
				Action: func(c *cli.Context) error {
					return runList(c, getConfigDirs(c))
				},
			},
			{
				Name:    "next-port",
				Aliases: []string{"free-port", "allocate"},
				Usage:   "Find and allocate clean, conflict-free ports from the safe developer range (20000-29999)",
				Description: "Scans the safe developer port band (20000-29999), excluding ports already declared in any workspace config,\n" +
					"system/infrastructure blacklist ports, and active socket listeners. Perfect for configuring .env files.",
				Flags: []cli.Flag{
					&cli.IntFlag{
						Name:    "count",
						Aliases: []string{"n"},
						Value:   1,
						Usage:   "Number of free ports to allocate",
					},
					&cli.BoolFlag{
						Name:    "consecutive",
						Aliases: []string{"c"},
						Usage:   "Require allocated ports to be contiguous/sequential (e.g. 20010, 20011)",
					},
					&cli.IntFlag{
						Name:    "start",
						Aliases: []string{"s"},
						Usage:   "Port number to start searching from within the range",
					},
					&cli.StringFlag{
						Name:    "range",
						Aliases: []string{"r"},
						Usage:   "Custom port range formatted as min-max (e.g. 21000-22000; default from settings.yaml)",
					},
					&cli.BoolFlag{
						Name:  "json",
						Usage: "Output allocated ports as a JSON array for automated scripting",
					},
				},
				Action: func(c *cli.Context) error {
					return runNextPort(c, getConfigDirs(c))
				},
			},
			{
				Name:      "snippet",
				Aliases:   []string{"prompt"},
				Usage:     "Generate Markdown project & port documentation snippet for AI coding agents",
				ArgsUsage: "<workspace>",
				Description: "Generates formatted Markdown detailing the workspace services, assigned ports, and runtime guidelines\n" +
					"bounded by <!-- turn:start --> and <!-- turn:end --> tags. Can write directly to AGENTS.md or copy to clipboard.",
				Flags: []cli.Flag{
					&cli.BoolFlag{
						Name:    "write",
						Aliases: []string{"w"},
						Usage:   "Write or update the snippet in AGENTS.md (or custom --file) without overwriting surrounding prompts",
					},
					&cli.StringFlag{
						Name:    "file",
						Aliases: []string{"f"},
						Usage:   "Custom documentation file path to write to (default: AGENTS.md)",
					},
					&cli.BoolFlag{
						Name:    "clipboard",
						Aliases: []string{"c"},
						Usage:   "Copy the generated Markdown snippet to macOS clipboard via pbcopy",
					},
					&cli.BoolFlag{
						Name:  "stdout",
						Usage: "Force printing snippet to stdout even when writing to file or copying to clipboard",
					},
				},
				Action: func(c *cli.Context) error {
					return runSnippet(c, getConfigDirs(c), c.Args().First())
				},
			},
			{
				Name:      "example",
				Aliases:   []string{"examples"},
				Usage:     "Inspect, list, or copy starter workspace configuration templates",
				ArgsUsage: "[name]",
				Description: "Turn provides built-in starter templates (fullstack, microservices). View templates or copy\n" +
					"them directly into ~/.config/turn/projects/<name>.yaml to create new workspaces rapidly.",
				Flags: []cli.Flag{
					&cli.BoolFlag{
						Name:    "copy",
						Aliases: []string{"c"},
						Usage:   "Copy example template into ~/.config/turn/projects/<name>.yaml",
					},
					&cli.StringFlag{
						Name:    "as",
						Aliases: []string{"a"},
						Usage:   "Custom filename for the copied configuration file (used with --copy)",
					},
					&cli.BoolFlag{
						Name:    "force",
						Aliases: []string{"f"},
						Usage:   "Overwrite existing configuration file in ~/.config/turn/projects when copying",
					},
					&cli.BoolFlag{
						Name:  "all",
						Usage: "Print all example configurations to stdout in sequence",
					},
					&cli.BoolFlag{
						Name:    "list",
						Aliases: []string{"l"},
						Usage:   "Display formatted table of available templates with descriptions and ports",
					},
				},
				Action: func(c *cli.Context) error {
					return runExample(c)
				},
			},
			{
				Name:        "config",
				Aliases:     []string{"edit"},
				Usage:       "Open user workspace configurations in editor or IDE (~/.config/turn)",
				Description: "Launches ~/.config/turn using $EDITOR, agy-ide, code, or open.",
				Action: func(c *cli.Context) error {
					return runConfig()
				},
			},
			{
				Name:    "update",
				Aliases: []string{"upgrade"},
				Usage:   "Update Turn to the latest release from GitHub",
				Description: "Checks GitHub for newer commits (git clone) or release assets (standalone binary) and performs\n" +
					"safe atomic update.",
				Flags: []cli.Flag{
					&cli.BoolFlag{
						Name:    "check",
						Aliases: []string{"c"},
						Usage:   "Check if an update is available without applying changes",
					},
					&cli.BoolFlag{
						Name:    "force",
						Aliases: []string{"f"},
						Usage:   "Force reinstall or recompile even if already on the latest version",
					},
					&cli.BoolFlag{
						Name:    "background",
						Aliases: []string{"b"},
						Usage:   "Internal non-blocking background check invoked by shell hook",
						Hidden:  true,
					},
				},
				Action: func(c *cli.Context) error {
					return runUpdate(c, getConfigDirs(c))
				},
			},
			{
				Name:  "init",
				Usage: "Emit shell integration script for ~/.zshrc or ~/.bashrc (auto-completion & directory tracking)",
				Description: "Prints shell functions enabling 'turn on' to change working directories, backward-compatible 'boot'\n" +
					"aliases, and rich tab-completions for Zsh and Bash.",
				Action: func(c *cli.Context) error {
					return runInit()
				},
			},
			{
				Name:  "uninstall",
				Usage: "Uninstall Turn, strip shell integrations from rc files, and remove binaries",
				Description: "Scans ~/.zshrc, ~/.bashrc, ~/.profile for Turn hooks, cleans them safely, and removes\n" +
					"cache state and executables. Workspace configs are preserved unless --purge is specified.",
				Flags: []cli.Flag{
					&cli.BoolFlag{
						Name:    "purge",
						Aliases: []string{"p"},
						Usage:   "Also purge personal configurations and settings in ~/.config/turn",
					},
					&cli.BoolFlag{
						Name:    "yes",
						Aliases: []string{"y"},
						Usage:   "Skip interactive confirmation prompt",
					},
					&cli.BoolFlag{
						Name:  "dry-run",
						Usage: "Preview all file deletions and shell modifications without making changes",
					},
				},
				Action: func(c *cli.Context) error {
					return uninstaller.Uninstall(uninstaller.Options{
						Purge:  c.Bool("purge"),
						Yes:    c.Bool("yes"),
						DryRun: c.Bool("dry-run"),
					})
				},
			},
		},
		Action: func(c *cli.Context) error {
			dirs := getConfigDirs(c)

			if c.Bool("list") {
				return runList(c, dirs)
			}
			if c.Bool("ports") {
				return runPorts(c, dirs)
			}
			if target := c.String("check"); target != "" {
				return runCheck(c, dirs, target)
			}
			if target := c.String("stop"); target != "" {
				return runOff(c, dirs, target)
			}

			if target := getFirstTarget(c); target != "" {
				switch target {
				case "ports", "status":
					return runPorts(c, dirs)
				case "list", "ls":
					return runList(c, dirs)
				case "next-port", "free-port", "allocate":
					return runNextPort(c, dirs)
				case "snippet", "prompt":
					return runSnippet(c, dirs, c.Args().Get(1))
				case "example", "examples":
					return runExample(c)
				case "config", "edit":
					return runConfig()
				case "update", "upgrade":
					return runUpdate(c, dirs)
				case "init":
					return runInit()
				default:
					return runOn(c, dirs, target)
				}
			}

			return cli.ShowAppHelp(c)
		},
	}

	if err := app.Run(os.Args); err != nil {
		fmt.Fprintf(os.Stderr, "%s✖ Error:%s %s\n", ui.Red, ui.Reset, err.Error())
		os.Exit(1)
	}
}
