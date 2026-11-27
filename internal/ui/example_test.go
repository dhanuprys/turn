package ui

import (
	"bytes"
	"strings"
	"testing"

	"activator/internal/config"
)

func TestPrintExamplesList(t *testing.T) {
	examples := []*config.Example{
		{
			Name:        "fullstack",
			Title:       "Fullstack Workspace",
			Description: "Example Fullstack Web Application",
			Services:    []string{"Backend API (:8080)", "Frontend UI (:3000)"},
			Docker:      []string{"postgres17", "redis"},
		},
	}

	var buf bytes.Buffer
	PrintExamplesList(&buf, examples)
	out := buf.String()

	if !strings.Contains(out, "Turn Workspace Examples") {
		t.Errorf("output missing header title")
	}
	if !strings.Contains(out, "fullstack") {
		t.Errorf("output missing example name 'fullstack'")
	}
	if !strings.Contains(out, "Backend API (:8080)") {
		t.Errorf("output missing service info")
	}
	if !strings.Contains(out, "postgres17, redis") {
		t.Errorf("output missing docker dependencies")
	}
}
