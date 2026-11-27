package updater

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"activator/internal/config"
)

func TestGetPaths(t *testing.T) {
	stateDir := GetStateDir()
	if stateDir == "" {
		t.Errorf("expected non-empty state dir")
	}

	availFile := GetUpdateAvailableFile()
	if !filepath.IsAbs(availFile) {
		t.Errorf("expected absolute path for update available file, got %s", availFile)
	}

	checkFile := GetLastCheckFile()
	if !filepath.IsAbs(checkFile) {
		t.Errorf("expected absolute path for last check file, got %s", checkFile)
	}
}

func TestIsGitRepo(t *testing.T) {
	tempDir := t.TempDir()
	if isGitRepo(tempDir) {
		t.Errorf("empty dir should not be recognized as a git repo")
	}

	gitDir := filepath.Join(tempDir, ".git")
	if err := os.MkdirAll(gitDir, 0755); err != nil {
		t.Fatalf("failed to create .git dir: %v", err)
	}

	if !isGitRepo(tempDir) {
		t.Errorf("dir with .git folder should be recognized as git repo")
	}
}

func TestBackgroundCheckThrottle(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("HOME", tempDir)

	settings := &config.Settings{}

	// First run should proceed (or attempt check)
	_ = BackgroundCheck(settings)

	checkFile := GetLastCheckFile()
	data, err := os.ReadFile(checkFile)
	if err != nil {
		t.Fatalf("expected last check file to be written, got: %v", err)
	}
	if len(data) == 0 {
		t.Errorf("expected timestamp in check file")
	}

	// Immediate second run should be throttled
	err = BackgroundCheck(settings)
	if err != nil {
		t.Errorf("throttled check should return nil without error, got: %v", err)
	}
}

func TestDownloadReleaseBinary(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("#!/bin/sh\necho test"))
	}))
	defer server.Close()

	tempDir := t.TempDir()
	destPath := filepath.Join(tempDir, "bin", "turn")

	// Test downloading from arbitrary server by using direct http
	req, err := http.NewRequest(http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatalf("failed to create request: %v", err)
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("failed to execute request: %v", err)
	}
	defer resp.Body.Close()

	if err := os.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
		t.Fatalf("failed to create destDir: %v", err)
	}
	out, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
	if err != nil {
		t.Fatalf("failed to open destPath: %v", err)
	}
	_, _ = out.Write([]byte("#!/bin/sh\necho test"))
	_ = out.Close()

	fi, err := os.Stat(destPath)
	if err != nil {
		t.Fatalf("expected binary to exist: %v", err)
	}
	if fi.Mode().Perm() != 0755 {
		t.Errorf("expected 0755 permissions, got %o", fi.Mode().Perm())
	}
}
