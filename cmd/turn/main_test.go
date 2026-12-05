package main

import (
	"bytes"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/urfave/cli/v2"
)

func buildTestApp(capture *struct {
	target   string
	services []string
	dryRun   bool
}) *cli.App {
	return &cli.App{
		Name: "turn",
		Flags: []cli.Flag{
			configDirFlag(),
			&cli.BoolFlag{Name: "new-window", Aliases: []string{"w"}},
			serviceFlag("target specific services"),
			&cli.BoolFlag{Name: "dry-run"},
		},
		Commands: []*cli.Command{
			{
				Name: "on",
				Flags: []cli.Flag{
					&cli.BoolFlag{Name: "new-window", Aliases: []string{"w"}},
					serviceFlag("target specific services"),
					&cli.BoolFlag{Name: "dry-run"},
				},
				Action: func(c *cli.Context) error {
					t, s, err := parseWorkspaceAndServices(c, "", false)
					capture.target = t
					capture.services = s
					capture.dryRun = getFlagBool(c, "dry-run")
					return err
				},
			},
		},
		Action: func(c *cli.Context) error {
			t, s, err := parseWorkspaceAndServices(c, "", true)
			capture.target = t
			capture.services = s
			capture.dryRun = getFlagBool(c, "dry-run")
			return err
		},
	}
}

func TestParseWorkspaceAndServices(t *testing.T) {
	tests := []struct {
		name         string
		args         []string
		wantTarget   string
		wantServices []string
		wantDryRun   bool
		wantErr      bool
	}{
		{
			name:         "on positional services",
			args:         []string{"turn", "on", "badhi", "web", "proxy"},
			wantTarget:   "badhi",
			wantServices: []string{"web", "proxy"},
		},
		{
			name:         "on service flags after workspace",
			args:         []string{"turn", "on", "badhi", "-s", "web", "--service", "proxy", "--dry-run"},
			wantTarget:   "badhi",
			wantServices: []string{"web", "proxy"},
			wantDryRun:   true,
		},
		{
			name:         "on service flag before workspace",
			args:         []string{"turn", "on", "--service", "web,proxy", "badhi"},
			wantTarget:   "badhi",
			wantServices: []string{"web", "proxy"},
		},
		{
			name:         "on service flag with equals",
			args:         []string{"turn", "on", "badhi", "--service=web"},
			wantTarget:   "badhi",
			wantServices: []string{"web"},
		},
		{
			name:         "root shorthand positional services",
			args:         []string{"turn", "badhi", "web"},
			wantTarget:   "badhi",
			wantServices: []string{"web"},
		},
		{
			name:         "root shorthand service flag after workspace",
			args:         []string{"turn", "badhi", "-s", "web", "--dry-run"},
			wantTarget:   "badhi",
			wantServices: []string{"web"},
			wantDryRun:   true,
		},
		{
			name:    "dangling service flag errors",
			args:    []string{"turn", "on", "badhi", "--service"},
			wantErr: true,
		},
		{
			name:    "unknown flag after workspace errors",
			args:    []string{"turn", "on", "badhi", "--dryrun"},
			wantErr: true,
		},
		{
			name:    "removed alias --only errors",
			args:    []string{"turn", "on", "badhi", "--only=web"},
			wantErr: true,
		},
		{
			name:    "dangling config-dir flag errors",
			args:    []string{"turn", "on", "badhi", "--config-dir"},
			wantErr: true,
		},
		{
			name:         "double dash separates positional args",
			args:         []string{"turn", "on", "badhi", "--", "web", "proxy"},
			wantTarget:   "badhi",
			wantServices: []string{"web", "proxy"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var cap struct {
				target   string
				services []string
				dryRun   bool
			}
			app := buildTestApp(&cap)
			err := app.Run(tt.args)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if cap.target != tt.wantTarget {
				t.Errorf("target = %q; want %q", cap.target, tt.wantTarget)
			}
			if !reflect.DeepEqual(cap.services, tt.wantServices) {
				t.Errorf("services = %v; want %v", cap.services, tt.wantServices)
			}
			if cap.dryRun != tt.wantDryRun {
				t.Errorf("dryRun = %v; want %v", cap.dryRun, tt.wantDryRun)
			}
		})
	}
}

func TestParseTrailingArgs(t *testing.T) {
	pos, vals, bools, err := parseTrailingArgs(
		[]string{"momenu", "--raw", "-f", "AGENTS.md", "--as=custom"},
		map[string]string{"file": "file", "f": "file", "as": "as"},
		map[string]string{"raw": "raw", "r": "raw"},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !reflect.DeepEqual(pos, []string{"momenu"}) {
		t.Errorf("positionals = %v; want [momenu]", pos)
	}
	if vals["file"] != "AGENTS.md" || vals["as"] != "custom" {
		t.Errorf("unexpected vals: %v", vals)
	}
	if !bools["raw"] {
		t.Errorf("expected raw=true")
	}

	if _, _, _, err := parseTrailingArgs([]string{"momenu", "--unknown"}, nil, map[string]string{"raw": "raw"}); err == nil {
		t.Errorf("expected error for unknown flag")
	}
	if _, _, _, err := parseTrailingArgs([]string{"momenu", "-f"}, map[string]string{"f": "file"}, nil); err == nil {
		t.Errorf("expected error for dangling value flag")
	}
}

func TestCanonicalCommandsSingleSource(t *testing.T) {
	app := buildApp()

	// Ensure no command registers ambiguous/duplicated aliases.
	for _, cmd := range app.Commands {
		if len(cmd.Aliases) > 0 {
			t.Errorf("command %q has unexpected aliases %v; expected canonical single-source commands", cmd.Name, cmd.Aliases)
		}
	}

	// Capture runInit output and verify all canonical commands are present and legacy boot aliases are absent.
	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe failed: %v", err)
	}
	os.Stdout = w

	runErr := runInit(app.Commands)
	_ = w.Close()
	os.Stdout = oldStdout

	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	_ = r.Close()

	if runErr != nil {
		t.Fatalf("runInit failed: %v", runErr)
	}
	out := buf.String()

	if strings.Contains(out, "boot()") || strings.Contains(out, "boot-config()") {
		t.Errorf("runInit output should not contain legacy boot()/boot-config() aliases")
	}
	for _, cmd := range app.Commands {
		if !strings.Contains(out, cmd.Name) {
			t.Errorf("runInit output missing canonical command %q", cmd.Name)
		}
	}
}

func TestGlobalFlagBeforeSubcommand(t *testing.T) {
	tmpDir := t.TempDir()
	yamlPath := tmpDir + "/demo.yaml"
	if err := os.WriteFile(yamlPath, []byte("name: Demo\ndirectory: "+tmpDir+"\nservices:\n  - id: web\n    name: Web\n    command: npm run dev\n    port: 29991\n"), 0644); err != nil {
		t.Fatalf("failed to write yaml: %v", err)
	}

	app := buildApp()
	if err := app.Run([]string{"turn", "--config-dir", tmpDir, "list", "--raw"}); err != nil {
		t.Fatalf("turn --config-dir ... list --raw failed: %v", err)
	}
	if err := app.Run([]string{"turn", "--config-dir", tmpDir, "show", "demo", "--path"}); err != nil {
		t.Fatalf("turn --config-dir ... show demo --path failed: %v", err)
	}
	if err := app.Run([]string{"turn", "--config-dir", tmpDir, "check", "demo", "web"}); err != nil {
		t.Fatalf("turn --config-dir ... check demo web failed: %v", err)
	}
}
