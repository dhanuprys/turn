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

	// 2. Environment variable override
	if env := os.Getenv("TURN_CONFIG_DIR"); env != "" {
		addDir(env)
	}

	// 3. Current working directory ./configs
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

func configDirFlag() *cli.StringFlag {
	return &cli.StringFlag{
		Name:    "config-dir",
		Usage:   "Directory containing workspace YAML configs (default: ~/.config/turn/projects)",
		EnvVars: []string{"TURN_CONFIG_DIR"},
	}
}

func serviceFlag(usage string) *cli.StringSliceFlag {
	return &cli.StringSliceFlag{
		Name:    "service",
		Aliases: []string{"s"},
		Usage:   usage,
	}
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
			if arg == "on" {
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

func parseWorkspaceAndServices(c *cli.Context, initialTarget string, skipRootVerb bool) (string, []string, error) {
	target := initialTarget
	var services []string

	// Include values already parsed by urfave/cli before any positional args.
	services = append(services, c.StringSlice("service")...)
	for _, ctx := range c.Lineage() {
		if ctx == c {
			continue
		}
		services = append(services, ctx.StringSlice("service")...)
	}

	args := c.Args().Slice()
	endOfFlags := false
	for i := 0; i < len(args); i++ {
		arg := args[i]

		if endOfFlags {
			if skipRootVerb && target == "" && arg == "on" {
				skipRootVerb = false
				continue
			}
			if target == "" {
				target = arg
			} else {
				services = append(services, arg)
			}
			continue
		}

		switch {
		case arg == "--":
			endOfFlags = true
		case arg == "--service" || arg == "-s":
			if i+1 >= len(args) {
				return "", nil, fmt.Errorf("flag %s requires a service name", arg)
			}
			services = append(services, args[i+1])
			i++
		case strings.HasPrefix(arg, "--service="):
			services = append(services, strings.TrimPrefix(arg, "--service="))
		case strings.HasPrefix(arg, "-s="):
			services = append(services, strings.TrimPrefix(arg, "-s="))
		case arg == "--config-dir":
			if i+1 >= len(args) {
				return "", nil, fmt.Errorf("flag %s requires a value", arg)
			}
			i++
		case strings.HasPrefix(arg, "--config-dir="):
			// Already consumed by getConfigDirs
		case arg == "--new-window" || arg == "-w" || arg == "--dry-run" ||
			arg == "--skip-active" || arg == "--force" || arg == "-f" ||
			arg == "--help" || arg == "-h":
			// Known boolean flags handled by getFlagBool
		case strings.HasPrefix(arg, "-"):
			return "", nil, fmt.Errorf("unknown flag: %s", arg)
		default:
			if skipRootVerb && target == "" && arg == "on" {
				skipRootVerb = false
				continue
			}
			if target == "" {
				target = arg
			} else {
				services = append(services, arg)
			}
		}
	}

	return target, services, nil
}

// parseTrailingArgs parses positional arguments and flags that appear after a positional target
// (e.g. `turn show my-app --raw`, `turn snippet my-app -f AGENTS.md`).
// valueFlags maps long/short flag forms (without leading dashes) to canonical flag names.
// boolFlags maps long/short flag forms (without leading dashes) to canonical flag names.
func parseTrailingArgs(args []string, valueFlags map[string]string, boolFlags map[string]string) (positionals []string, values map[string]string, bools map[string]bool, err error) {
	values = make(map[string]string)
	bools = make(map[string]bool)
	endOfFlags := false

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if endOfFlags {
			positionals = append(positionals, arg)
			continue
		}
		if arg == "--" {
			endOfFlags = true
			continue
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			positionals = append(positionals, arg)
			continue
		}

		// Handle --flag=val or -f=val
		if eqIdx := strings.IndexByte(arg, '='); eqIdx > 0 {
			flagKey := strings.TrimLeft(arg[:eqIdx], "-")
			val := arg[eqIdx+1:]
			if canonical, ok := valueFlags[flagKey]; ok {
				values[canonical] = val
				continue
			}
			return nil, nil, nil, fmt.Errorf("unknown flag: %s", arg[:eqIdx])
		}

		flagKey := strings.TrimLeft(arg, "-")
		if canonical, ok := boolFlags[flagKey]; ok {
			bools[canonical] = true
			continue
		}
		if canonical, ok := valueFlags[flagKey]; ok {
			if i+1 >= len(args) {
				return nil, nil, nil, fmt.Errorf("flag %s requires a value", arg)
			}
			values[canonical] = args[i+1]
			i++
			continue
		}
		return nil, nil, nil, fmt.Errorf("unknown flag: %s", arg)
	}

	return positionals, values, bools, nil
}

func runOn(c *cli.Context, configDirs []string, initialTarget string, skipRootVerb bool) error {
	target, serviceSelectors, err := parseWorkspaceAndServices(c, initialTarget, skipRootVerb)
	if err != nil {
		return err
	}
	if target == "" {
		return fmt.Errorf("no workspace specified. Usage: turn on <workspace> [service...]\nRun 'turn list' to see available workspaces")
	}

	ws, err := config.FindWorkspace(target, configDirs...)
	if err != nil {
		return err
	}

	ws, err = config.FilterServices(ws, serviceSelectors)
	if err != nil {
		return err
	}

	settings, err := config.LoadSettings(configDirs...)
	if err != nil {
		return err
	}

	opts := launcher.LaunchOptions{
		NewWindow:       getFlagBool(c, "new-window", "w"),
		DryRun:          getFlagBool(c, "dry-run"),
		SkipActive:      getFlagBool(c, "skip-active"),
		RestrictedPorts: settings.GetRestrictedPorts(),
	}
	allWorkspaces, _ := config.FindConfigs(configDirs...)

	if err := launcher.Launch(ws, allWorkspaces, opts); err != nil {
		return err
	}

	// Output workspace target directory to stdout for shell wrapper redirection
	if !opts.DryRun && ws.Directory != "" {
		fmt.Println(ws.Directory)
	}

	return nil
}

func runOff(c *cli.Context, configDirs []string, initialTarget string) error {
	target, serviceSelectors, err := parseWorkspaceAndServices(c, initialTarget, false)
	if err != nil {
		return err
	}
	if target == "" {
		return fmt.Errorf("no workspace specified. Usage: turn off <workspace> [service...]\nRun 'turn list' to see available workspaces")
	}

	ws, err := config.FindWorkspace(target, configDirs...)
	if err != nil {
		return err
	}

	ws, err = config.FilterServices(ws, serviceSelectors)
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

	settings, err := config.LoadSettings(configDirs...)
	if err != nil {
		return err
	}

	statuses, conflicts := port.ScanAllWithRestricted(workspaces, settings.GetRestrictedPorts())
	showOnlyConflicts := c.Bool("conflicts")
	if showOnlyConflicts {
		// Filter statuses to only those with cross-workspace, duplicate, or restricted conflicts
		var filtered []port.PortStatus
		for _, s := range statuses {
			if len(s.Workspaces) > 1 || s.Duplicate || (s.Restricted && len(s.Workspaces) > 0) {
				filtered = append(filtered, s)
			}
		}
		ui.PrintPortsTable(os.Stderr, filtered, conflicts, len(workspaces))
	} else {
		ui.PrintPortsTable(os.Stderr, statuses, conflicts, len(workspaces))
	}
	return nil
}

func runCheck(c *cli.Context, configDirs []string, initialTarget string) error {
	target, serviceSelectors, err := parseWorkspaceAndServices(c, initialTarget, false)
	if err != nil {
		return err
	}
	if target == "" {
		return fmt.Errorf("no workspace specified. Usage: turn check <workspace> [service...]\nRun 'turn list' to see available workspaces")
	}

	ws, err := config.FindWorkspace(target, configDirs...)
	if err != nil {
		return err
	}

	ws, err = config.FilterServices(ws, serviceSelectors)
	if err != nil {
		return err
	}

	settings, err := config.LoadSettings(configDirs...)
	if err != nil {
		return err
	}

	allWorkspaces, _ := config.FindConfigs(configDirs...)
	statuses := port.ScanWorkspaceWithRestricted(ws, settings.GetRestrictedPorts(), allWorkspaces...)
	ui.PrintCheck(os.Stderr, ws, statuses)
	return nil
}

func runList(c *cli.Context, configDirs []string) error {
	if svcWs := c.String("services"); svcWs != "" {
		ws, err := config.FindWorkspace(svcWs, configDirs...)
		if err != nil {
			return err
		}
		for _, svc := range ws.Services {
			fmt.Println(config.ServiceIdentifier(svc))
		}
		return nil
	}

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

	validateDirs := c.Bool("validate")
	ui.PrintList(os.Stdout, workspaces, validateDirs)
	return nil
}

func runShow(c *cli.Context, configDirs []string, target string) error {
	rawFlag := c.Bool("raw")
	pathFlag := c.Bool("path")
	jsonFlag := c.Bool("json")

	positionals, vals, bools, err := parseTrailingArgs(
		c.Args().Slice(),
		map[string]string{"config-dir": "config-dir"},
		map[string]string{"raw": "raw", "r": "raw", "path": "path", "p": "path", "json": "json"},
	)
	if err != nil {
		return err
	}
	if bools["raw"] {
		rawFlag = true
	}
	if bools["path"] {
		pathFlag = true
	}
	if bools["json"] {
		jsonFlag = true
	}
	if d, ok := vals["config-dir"]; ok && d != "" {
		configDirs = resolveConfigDirs(d)
	}
	if target == "" && len(positionals) > 0 {
		target = positionals[0]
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

	positionals, vals, bools, err := parseTrailingArgs(
		c.Args().Slice(),
		map[string]string{"file": "file", "f": "file", "config-dir": "config-dir"},
		map[string]string{"write": "write", "w": "write", "clipboard": "clipboard", "c": "clipboard", "stdout": "stdout"},
	)
	if err != nil {
		return err
	}
	if bools["write"] {
		writeToFile = true
	}
	if bools["clipboard"] {
		copyClipboard = true
	}
	if bools["stdout"] {
		forceStdout = true
	}
	if f, ok := vals["file"]; ok {
		targetFile = f
		writeToFile = true
	}
	if d, ok := vals["config-dir"]; ok && d != "" {
		configDirs = resolveConfigDirs(d)
	}
	if target == "" && len(positionals) > 0 {
		target = positionals[0]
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
	copyFlag := c.Bool("copy")
	asName := c.String("as")
	forceFlag := c.Bool("force")
	allFlag := c.Bool("all")
	listFlag := c.Bool("list")
	configDir := c.String("config-dir")

	positionals, vals, bools, err := parseTrailingArgs(
		c.Args().Slice(),
		map[string]string{"as": "as", "a": "as", "config-dir": "config-dir"},
		map[string]string{"copy": "copy", "c": "copy", "force": "force", "f": "force", "list": "list", "l": "list", "all": "all"},
	)
	if err != nil {
		return err
	}
	if bools["copy"] {
		copyFlag = true
	}
	if bools["force"] {
		forceFlag = true
	}
	if bools["list"] {
		listFlag = true
	}
	if bools["all"] {
		allFlag = true
	}
	if a, ok := vals["as"]; ok {
		asName = a
		copyFlag = true
	}
	if d, ok := vals["config-dir"]; ok && d != "" {
		configDir = d
	}

	var exampleDirs []string
	if configDir != "" {
		expanded := config.ExpandPath(configDir)
		if filepath.Base(expanded) == "examples" {
			exampleDirs = append(exampleDirs, expanded)
		} else {
			exampleDirs = append(exampleDirs, filepath.Join(expanded, "examples"))
		}
	}

	target := ""
	if len(positionals) > 0 {
		target = positionals[0]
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
	settingsYaml := filepath.Join(userDir, "settings.yaml")
	settingsYml := filepath.Join(userDir, "settings.yml")
	if _, err1 := os.Stat(settingsYaml); os.IsNotExist(err1) {
		if _, err2 := os.Stat(settingsYml); os.IsNotExist(err2) {
			if err := os.WriteFile(settingsYaml, []byte(config.DefaultSettingsTemplate()), 0644); err != nil {
				return fmt.Errorf("failed to create starter settings.yaml: %w", err)
			}
		}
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

func runInit(cmds []*cli.Command) error {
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

	var passthroughNames []string
	var zshLines []string
	var bashWords []string

	for _, cmd := range cmds {
		bashWords = append(bashWords, cmd.Name)
		if cmd.Name != "on" {
			passthroughNames = append(passthroughNames, cmd.Name)
		}
		escapedUsage := strings.ReplaceAll(cmd.Usage, "'", `'\''`)
		zshLines = append(zshLines, fmt.Sprintf("            '%s:%s'", cmd.Name, escapedUsage))
	}

	passthroughPattern := strings.Join(passthroughNames, "|") + "|help|-h|--help|-v|--version"
	zshCmdBlock := strings.Join(zshLines, "\n")
	bashSubcommands := strings.Join(bashWords, " ") + " --help --new-window -w --service -s --skip-active --dry-run"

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
    case "$cmd" in
        on)
            shift
            local target_dir
            target_dir="$(command turn on "$@")"
            local ret=$?
            if [ $ret -eq 0 ] && [ -n "$target_dir" ] && [ -d "$target_dir" ]; then
                cd "$target_dir"
            fi
            return $ret
            ;;
        %s)
            command turn "$@"
            ;;
        "")
            command turn --help
            ;;
        -*)
            local out
            out="$(command turn "$@")"
            local ret=$?
            if [ $ret -eq 0 ] && [ -n "$out" ] && [ -d "$out" ]; then
                cd "$out"
            elif [ -n "$out" ]; then
                printf '%%s\n' "$out"
            fi
            return $ret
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

# Zsh auto-completion
if [ -n "$ZSH_VERSION" ]; then
    _turn_completion() {
        local -a workspaces subcommands services
        workspaces=(${(f)"$(turn list --raw 2>/dev/null)"})

        subcommands=(
%s
            '-w:Open in dedicated new Terminal window'
            '--new-window:Open in dedicated new Terminal window'
            '-s:Target only specific service(s) by name, ID, dir, or port'
            '--service:Target only specific service(s) by name, ID, dir, or port'
            '--skip-active:Skip launching services that are already running'
            '--dry-run:Preview AppleScript commands without executing'
            '-h:Display help'
            '--help:Display help'
        )

        if (( CURRENT == 2 )); then
            _describe -t subcommands 'commands' subcommands
            _describe -t workspaces 'available workspaces' workspaces
            return 0
        fi

        local cmd="${words[2]}"
        if (( CURRENT == 3 )); then
            case "$cmd" in
                on|off|check|show|snippet)
                    _describe -t workspaces 'available workspaces' workspaces
                    return 0
                    ;;
                *)
                    services=(${(f)"$(turn list --services "$cmd" --raw 2>/dev/null)"})
                    if (( ${#services} > 0 )); then
                        _describe -t services 'services' services
                        return 0
                    fi
                    ;;
            esac
        elif (( CURRENT >= 4 )); then
            local ws=""
            case "$cmd" in
                on|off|check)
                    ws="${words[3]}"
                    ;;
                *)
                    ws="$cmd"
                    ;;
            esac
            if [ -n "$ws" ]; then
                services=(${(f)"$(turn list --services "$ws" --raw 2>/dev/null)"})
                if (( ${#services} > 0 )); then
                    _describe -t services 'services' services
                    return 0
                fi
            fi
        fi
    }

    if (( $+functions[compdef] )); then
        compdef _turn_completion turn 2>/dev/null || true
    fi
fi

# Bash auto-completion
if [ -n "$BASH_VERSION" ]; then
    _turn_bash_completion() {
        local cur prev cmd
        cur="${COMP_WORDS[COMP_CWORD]}"
        prev="${COMP_WORDS[COMP_CWORD-1]}"
        cmd="${COMP_WORDS[1]}"
        local subcommands="%s"
        if [ "$COMP_CWORD" -eq 1 ]; then
            local workspaces
            workspaces="$(turn list --raw 2>/dev/null)"
            COMPREPLY=($(compgen -W "${subcommands} ${workspaces}" -- "$cur"))
        elif [ "$COMP_CWORD" -eq 2 ]; then
            case "$prev" in
                on|off|check|show|snippet)
                    local workspaces
                    workspaces="$(turn list --raw 2>/dev/null)"
                    COMPREPLY=($(compgen -W "${workspaces}" -- "$cur"))
                    ;;
                example)
                    COMPREPLY=($(compgen -W "fullstack microservices" -- "$cur"))
                    ;;
                *)
                    local services
                    services="$(turn list --services "$prev" --raw 2>/dev/null)"
                    if [ -n "$services" ]; then
                        COMPREPLY=($(compgen -W "${services} --service -s --skip-active --dry-run -w" -- "$cur"))
                    fi
                    ;;
            esac
        else
            local ws=""
            case "$cmd" in
                on|off|check)
                    ws="${COMP_WORDS[2]}"
                    ;;
                *)
                    ws="$cmd"
                    ;;
            esac
            if [ -n "$ws" ]; then
                local services
                services="$(turn list --services "$ws" --raw 2>/dev/null)"
                COMPREPLY=($(compgen -W "${services} --service -s --skip-active --dry-run -w" -- "$cur"))
            fi
        fi
    }
    complete -F _turn_bash_completion turn 2>/dev/null || true
fi
`, safeExeDir, passthroughPattern, zshCmdBlock, bashSubcommands)

	fmt.Print(script)
	return nil
}

func buildApp() *cli.App {
	cli.AppHelpTemplate = fmt.Sprintf(`%s╭─ ⚡ Turn — macOS Terminal Workspace Engine (v{{.Version}}) ───────────────────────╮
│  {{.Usage}}                                                           │
╰────────────────────────────────────────────────────────────────────────╯%s

%sUSAGE%s
  turn on <workspace> [service...] [flags]   Boot all or selected services
  turn <workspace> [service...] [flags]      Shorthand for 'turn on'
  turn off <workspace> [service...] [flags]  Gracefully stop services
  turn <command> [arguments...]

%sCOMMANDS%s
  %son%s             Boot workspace services and cd to project root
  %soff%s            Gracefully stop active services on workspace ports
  %scheck%s          Audit port availability and detect conflicts
  %sports%s          Display global port allocation & collision matrix
  %slist%s           List all registered workspace profiles
  %sshow%s           Inspect workspace configuration, YAML, or path
  %snext-port%s      Allocate clean, conflict-free port (20000-29999)
  %ssnippet%s        Generate AI coding agent architecture snippet
  %sexample%s        Inspect or copy workspace starter templates
  %sconfig%s         Open ~/.config/turn in your editor
  %supdate%s         Update Turn to the latest version
  %sinit%s           Emit shell integration for ~/.zshrc or ~/.bashrc
  %suninstall%s      Uninstall Turn and clean shell integration

%sGLOBAL FLAGS%s
  -w, --new-window        Launch tabs in a dedicated new Terminal window
  -s, --service <name>    Target only specific service(s) (repeatable/comma-separated)
  --skip-active           Skip launching services that are already running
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
		ui.Cyan+ui.Bold, ui.Reset,
		ui.Mint+ui.Bold, ui.Reset,
		ui.Violet+ui.Bold, ui.Reset,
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

	var app *cli.App
	app = &cli.App{
		Name:    "turn",
		Version: updater.CurrentVersion,
		Usage:   "High-performance macOS workspace launcher, development orchestrator & port manager",
		Description: "Turn orchestrates multi-service local development stacks across tabbed macOS Terminal sessions,\n" +
			"audits network ports concurrently, prevents address collisions, and provides deterministic\n" +
			"project context to AI coding agents (OpenCode, Claude Code, Cursor, Copilot).",
		Flags: []cli.Flag{
			configDirFlag(),
			&cli.BoolFlag{
				Name:    "new-window",
				Aliases: []string{"w"},
				Usage:   "Launch workspace services in a dedicated new macOS Terminal window",
			},
			serviceFlag("Run or target only specific service(s) by name, ID, directory, or port"),
			&cli.BoolFlag{
				Name:  "skip-active",
				Usage: "Skip launching services that are already running for this workspace",
			},
			&cli.BoolFlag{
				Name:  "dry-run",
				Usage: "Preview generated AppleScript commands and paths without executing",
			},
		},
		Commands: []*cli.Command{
			{
				Name:      "on",
				Usage:     "Boot workspace services in macOS Terminal tabs and cd shell to project root",
				ArgsUsage: "<workspace> [service...]",
				Description: "Loads the workspace profile from ~/.config/turn/projects/<workspace>.yaml, checks for port conflicts,\n" +
					"and spawns all services (or only selected ones) in dedicated Terminal.app tabs in a single batch.",
				Flags: []cli.Flag{
					configDirFlag(),
					&cli.BoolFlag{
						Name:    "new-window",
						Aliases: []string{"w"},
						Usage:   "Launch tabs in a dedicated new Terminal window",
					},
					serviceFlag("Launch only specific service(s) by name, ID, directory, or port (repeatable or comma-separated)"),
					&cli.BoolFlag{
						Name:  "skip-active",
						Usage: "Skip launching services that are already running for this workspace",
					},
					&cli.BoolFlag{
						Name:  "dry-run",
						Usage: "Preview generated AppleScript without launching Terminal tabs",
					},
				},
				Action: func(c *cli.Context) error {
					return runOn(c, getConfigDirs(c), "", false)
				},
			},
			{
				Name:      "off",
				Usage:     "Gracefully terminate running services listening on workspace ports",
				ArgsUsage: "<workspace> [service...]",
				Description: "Finds all active process listeners bound to ports declared in the workspace configuration\n" +
					"and sends SIGTERM (with SIGKILL escalation). Foreign processes are skipped unless --force is given.",
				Flags: []cli.Flag{
					configDirFlag(),
					serviceFlag("Stop only specific service(s) by name, ID, directory, or port (repeatable or comma-separated)"),
					&cli.BoolFlag{
						Name:    "force",
						Aliases: []string{"f"},
						Usage:   "Force terminate foreign processes occupying declared workspace ports",
					},
				},
				Action: func(c *cli.Context) error {
					return runOff(c, getConfigDirs(c), "")
				},
			},
			{
				Name:        "check",
				Usage:       "Audit port availability and detect process conflicts for a specific workspace",
				ArgsUsage:   "<workspace> [service...]",
				Description: "Verifies whether each service port in the target workspace (or selected services) is free or already bound by an active process.",
				Flags: []cli.Flag{
					configDirFlag(),
					serviceFlag("Check only specific service(s) by name, ID, directory, or port (repeatable or comma-separated)"),
				},
				Action: func(c *cli.Context) error {
					return runCheck(c, getConfigDirs(c), "")
				},
			},
			{
				Name:  "ports",
				Usage: "Display global port allocation map, active listeners, and detect cross-workspace collisions",
				Description: "Concurrently scans every port configured across all workspace YAML files\n" +
					"and identifies listening PIDs, command names, and collisions.",
				Flags: []cli.Flag{
					configDirFlag(),
					&cli.BoolFlag{
						Name:    "conflicts",
						Aliases: []string{"c"},
						Usage:   "Show only ports that are in conflict (declared by multiple workspaces or restricted)",
					},
				},
				Action: func(c *cli.Context) error {
					return runPorts(c, getConfigDirs(c))
				},
			},
			{
				Name:  "list",
				Usage: "List all available workspace configurations",
				Description: "Scans ~/.config/turn/projects and displays registered workspace keys with usage hints.\n" +
					"Pass --validate to check whether each workspace's configured directory still exists on disk.",
				Flags: []cli.Flag{
					configDirFlag(),
					&cli.BoolFlag{
						Name:  "raw",
						Usage: "Print only workspace keys (one per line) for shell scripting or piping",
					},
					&cli.StringFlag{
						Name:  "services",
						Usage: "Print service identifiers for a specific workspace (one per line)",
					},
					&cli.BoolFlag{
						Name:  "validate",
						Usage: "Check whether each workspace's configured directory exists on disk and report missing/invalid paths",
					},
				},
				Action: func(c *cli.Context) error {
					return runList(c, getConfigDirs(c))
				},
			},
			{
				Name:      "show",
				Usage:     "Inspect raw YAML configuration, file path, or JSON for a workspace",
				ArgsUsage: "<workspace>",
				Description: "Displays the workspace's YAML configuration with syntax styling and metadata,\n" +
					"or outputs raw YAML / JSON / file path for scripting and piping.",
				Flags: []cli.Flag{
					configDirFlag(),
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
					return runShow(c, getConfigDirs(c), "")
				},
			},
			{
				Name:  "next-port",
				Usage: "Find and allocate clean, conflict-free ports from the safe developer range (20000-29999)",
				Description: "Scans the safe developer port band (20000-29999), excluding ports already declared in any workspace config,\n" +
					"system/infrastructure blacklist ports, and active socket listeners. Perfect for configuring .env files.",
				Flags: []cli.Flag{
					configDirFlag(),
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
					&cli.BoolFlag{
						Name:    "quiet",
						Aliases: []string{"q"},
						Usage:   "Print only port numbers without summary card",
					},
				},
				Action: func(c *cli.Context) error {
					return runNextPort(c, getConfigDirs(c))
				},
			},
			{
				Name:      "snippet",
				Usage:     "Generate Markdown project & port documentation snippet for AI coding agents",
				ArgsUsage: "<workspace>",
				Description: "Generates formatted Markdown detailing the workspace services, assigned ports, and runtime guidelines\n" +
					"bounded by <!-- turn:start --> and <!-- turn:end --> tags. Can write directly to AGENTS.md or copy to clipboard.",
				Flags: []cli.Flag{
					configDirFlag(),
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
					return runSnippet(c, getConfigDirs(c), "")
				},
			},
			{
				Name:      "example",
				Usage:     "Inspect, list, or copy starter workspace configuration templates",
				ArgsUsage: "[name]",
				Description: "Turn provides built-in starter templates (fullstack, microservices). View templates or copy\n" +
					"them directly into ~/.config/turn/projects/<name>.yaml to create new workspaces rapidly.",
				Flags: []cli.Flag{
					configDirFlag(),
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
				Usage:       "Open user workspace configurations in editor or IDE (~/.config/turn)",
				Description: "Launches ~/.config/turn using $EDITOR, agy-ide, code, or open.",
				Action: func(c *cli.Context) error {
					return runConfig()
				},
			},
			{
				Name:  "update",
				Usage: "Update Turn to the latest release from GitHub",
				Description: "Checks GitHub for newer commits (git clone) or release assets (standalone binary) and performs\n" +
					"safe atomic update.",
				Flags: []cli.Flag{
					configDirFlag(),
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
				Name:        "init",
				Usage:       "Emit shell integration script for ~/.zshrc or ~/.bashrc (auto-completion & directory tracking)",
				Description: "Prints shell functions enabling 'turn on' to change working directories and tab-completions for Zsh and Bash.",
				Action: func(c *cli.Context) error {
					return runInit(app.Commands)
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

			if target := getFirstTarget(c); target != "" {
				if target != "on" {
					if sub := c.App.Command(target); sub != nil {
						return sub.Run(c, c.Args().Slice()...)
					}
				}
				return runOn(c, dirs, "", true)
			}

			if len(c.StringSlice("service")) > 0 {
				return runOn(c, dirs, "", true)
			}

			return cli.ShowAppHelp(c)
		},
	}
	return app
}

func main() {
	app := buildApp()
	if err := app.Run(os.Args); err != nil {
		fmt.Fprintf(os.Stderr, "%s✖ Error:%s %s\n", ui.Red, ui.Reset, err.Error())
		os.Exit(1)
	}
}
