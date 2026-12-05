package config

import (
	"strings"
	"testing"
)

func sampleWorkspaceForFilter() *Workspace {
	return &Workspace{
		Key:       "stemsifast/all",
		Name:      "STEMSIFAST AIO",
		Directory: "/Users/dev/code/stemsifast",
		Services: []Service{
			{
				ID:        "uds",
				Name:      "User Directory Service",
				Directory: "/Users/dev/code/stemsifast/sup/user-directory-service",
				Command:   "API_PORT=30301 bun run serve",
				Port:      30301,
			},
			{
				Name:      "Auth Backend",
				Directory: "/Users/dev/code/stemsifast/sup/auth/auth-service",
				Command:   "PORT=30310 air",
				Port:      30310,
			},
			{
				Name:      "Auth Web UI",
				Directory: "/Users/dev/code/stemsifast/sup/auth/auth-frontend",
				Command:   "npm run dev -- --port 30311",
				Port:      30311,
			},
			{
				Name:      "API",
				Directory: "/Users/dev/code/stemsifast/apps/api",
				Command:   "PORT=30320 air",
				Port:      30320,
			},
			{
				Name:      "API Gateway",
				Directory: "/Users/dev/code/stemsifast/apps/gateway",
				Command:   "PORT=30321 air",
				Port:      30321,
			},
		},
		TotalServices: 5,
	}
}

func TestFilterServicesEmptyReturnsOriginal(t *testing.T) {
	ws := sampleWorkspaceForFilter()
	got, err := FilterServices(ws, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got.Services) != 5 {
		t.Fatalf("expected 5 services, got %d", len(got.Services))
	}
}

func TestFilterServicesExactPriority(t *testing.T) {
	ws := sampleWorkspaceForFilter()

	// Exact name "API" should not match "API Gateway"
	got, err := FilterServices(ws, []string{"api"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got.Services) != 1 || got.Services[0].Name != "API" {
		t.Fatalf("expected only 'API', got %+v", got.Services)
	}
	if got.TotalServices != 5 {
		t.Errorf("expected TotalServices=5, got %d", got.TotalServices)
	}

	// Exact ID match
	gotID, err := FilterServices(ws, []string{"uds"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(gotID.Services) != 1 || gotID.Services[0].Name != "User Directory Service" {
		t.Fatalf("expected User Directory Service via ID, got %+v", gotID.Services)
	}

	// Exact slug match
	gotSlug, err := FilterServices(ws, []string{"auth-web-ui"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(gotSlug.Services) != 1 || gotSlug.Services[0].Name != "Auth Web UI" {
		t.Fatalf("expected Auth Web UI via slug, got %+v", gotSlug.Services)
	}

	// Exact directory basename match
	gotDir, err := FilterServices(ws, []string{"auth-service"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(gotDir.Services) != 1 || gotDir.Services[0].Name != "Auth Backend" {
		t.Fatalf("expected Auth Backend via dir basename, got %+v", gotDir.Services)
	}

	// Exact port match (with and without colon)
	gotPort, err := FilterServices(ws, []string{":30310"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(gotPort.Services) != 1 || gotPort.Services[0].Name != "Auth Backend" {
		t.Fatalf("expected Auth Backend via port, got %+v", gotPort.Services)
	}
}

func TestFilterServicesPartialAndCommaPreservesOrder(t *testing.T) {
	ws := sampleWorkspaceForFilter()

	// Comma-separated selectors in reverse order + partial group match "auth"
	got, err := FilterServices(ws, []string{"30321,auth"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got.Services) != 3 {
		t.Fatalf("expected 3 services, got %d: %+v", len(got.Services), got.Services)
	}
	// Original YAML order must be preserved: Auth Backend, Auth Web UI, API Gateway
	want := []string{"Auth Backend", "Auth Web UI", "API Gateway"}
	for i, w := range want {
		if got.Services[i].Name != w {
			t.Errorf("service[%d] = %q; want %q", i, got.Services[i].Name, w)
		}
	}
}

func TestFilterServicesDeduplicates(t *testing.T) {
	ws := sampleWorkspaceForFilter()
	got, err := FilterServices(ws, []string{"uds", "30301", "user-directory-service"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got.Services) != 1 {
		t.Fatalf("expected 1 deduplicated service, got %d", len(got.Services))
	}
}

func TestFilterServicesNotFoundShowsAvailable(t *testing.T) {
	ws := sampleWorkspaceForFilter()
	_, err := FilterServices(ws, []string{"nonexistent"})
	if err == nil {
		t.Fatalf("expected error for unknown service, got nil")
	}
	msg := err.Error()
	if !strings.Contains(msg, "Available services:") || !strings.Contains(msg, "User Directory Service") {
		t.Errorf("expected available services list in error, got: %s", msg)
	}
}
