package main

import (
	"reflect"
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
			&cli.StringFlag{Name: "config-dir"},
			&cli.BoolFlag{Name: "new-window", Aliases: []string{"w"}},
			&cli.StringSliceFlag{Name: "service", Aliases: []string{"only", "o"}},
			&cli.BoolFlag{Name: "dry-run"},
			&cli.StringFlag{Name: "check", Aliases: []string{"c"}},
			&cli.StringFlag{Name: "stop", Aliases: []string{"s"}},
		},
		Commands: []*cli.Command{
			{
				Name:    "on",
				Aliases: []string{"boot"},
				Flags: []cli.Flag{
					&cli.BoolFlag{Name: "new-window", Aliases: []string{"w"}},
					&cli.StringSliceFlag{Name: "service", Aliases: []string{"s", "only", "o"}},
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
			name:         "on only flag with equals",
			args:         []string{"turn", "on", "badhi", "--only=web"},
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
